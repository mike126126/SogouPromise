package org.sogoupromise.asrpoc;

import android.content.Context;
import android.database.Cursor;
import android.database.sqlite.SQLiteDatabase;
import android.os.Environment;
import android.util.AtomicFile;
import org.json.*;
import java.io.*;
import java.security.MessageDigest;
import java.util.*;

/** Opt-in E2 import experiment. Source database and recordings are never written. */
final class HistoryImport {
    interface Check { void run() throws Exception; }
    private static final int RATE=16000, MAX_SECONDS=300;
    private static final String[] SEQS={"000000000010","000000000011"};
    private static final String PATH_PATTERN="\\d{4}\\.\\d{2}/\\d{2}\\.\\d{2}/\\d{8}_\\d{6}_[A-Za-z0-9_-]+\\.[wW][aA][vV]";
    static void run(Context context,File root,Check check)throws Exception{
        File reportFile=new File(root,"history-v14-report.json");
        if(!new File(root,"history-v14-request").isFile()||reportFile.exists()||new File(root,"history-v14-report.json.bak").exists())return;
        JSONObject report=new JSONObject().put("version","0.14-poc").put("status","error");
        JSONArray records=new JSONArray();report.put("records",records);
        File staging=null;
        try{
            check.run();
            File base=Environment.getExternalStorageDirectory().getCanonicalFile();
            File dbFile=context.getDatabasePath("b1pro.db");
            if(!dbFile.isFile())throw new IOException("OEM database absent");
            List<Row> rows=new ArrayList<>();
            Set<String> unique=new HashSet<>();
            Set<String> ambiguous=new HashSet<>();
            Map<String,Integer> pathCount=new HashMap<>();
            int total=0,missing=0,unsupported=0;
            try(SQLiteDatabase db=SQLiteDatabase.openDatabase(dbFile.getPath(),null,
                    SQLiteDatabase.OPEN_READONLY|SQLiteDatabase.NO_LOCALIZED_COLLATORS)){
                if(!db.isReadOnly())throw new IOException("DB not read-only");
                JSONArray columns=new JSONArray();
                Set<String> names=new HashSet<>();
                try(Cursor c=db.rawQuery("PRAGMA table_info(session)",null)){
                    while(c.moveToNext()){String name=c.getString(1);names.add(name);columns.put(name);}
                }
                report.put("session_columns",columns).put("database_read_only",true);
                if(!names.containsAll(Arrays.asList("sessionId","recognizePath","audioDuration")))
                    throw new IOException("OEM session schema does not match expected fields");
                try(Cursor c=db.rawQuery("SELECT sessionId, recognizePath, audioDuration FROM session WHERE recognizePath IS NOT NULL LIMIT 10001",null)){
                    while(c.moveToNext()){
                        if(++total>10000)throw new IOException("Catalog limit exceeded");
                        if(total%16==0)check.run();
                        String id=c.getString(0), path=c.getString(1);
                        if(id==null||!id.matches("-?[0-9]{1,20}")||path==null||!path.startsWith("/")){missing++;continue;}
                        if(!unique.add(id))ambiguous.add(id);
                        File file=new File(path).getCanonicalFile();
                        String prefix=base.getPath()+File.separator;
                        if(!file.getPath().startsWith(prefix)||!file.getPath().substring(prefix.length()).matches(PATH_PATTERN)||!file.isFile()){missing++;continue;}
                        String canonical=file.getPath();
                        pathCount.put(canonical,pathCount.getOrDefault(canonical,0)+1);
                        try{
                            Header h=Header.read(file);
                            if(h.samples<15L*RATE||h.samples>MAX_SECONDS*(long)RATE)continue;
                            rows.add(new Row(id,file,c.isNull(2)?"":c.getString(2),h));
                        }catch(IOException bad){unsupported++;}
                    }
                }
            }
            report.put("catalog_rows",total).put("missing_or_unmapped",missing).put("unsupported_wav",unsupported);
            rows.removeIf(r->ambiguous.contains(r.id)||pathCount.get(r.file.getPath())!=1);
            report.put("eligible_unique_rows",rows.size());
            if(rows.size()<2)throw new IOException("Need two unique supported saved recordings, 15-300 seconds");
            File inbox=new File(root,"inbox"),jobs=new File(root,"jobs"),dups=new File(root,"duplicates");
            Set<String> hashes=new HashSet<>();
            for(File parent:new File[]{jobs,dups}){
                File[] dirs=parent.listFiles();
                if(dirs==null)throw new IOException("Cannot read queue");
                for(File dir:dirs){
                    String n=dir.getName();
                    if(n.matches("[0-9]{12}-[a-f0-9]{64}"))hashes.add(n.substring(13));
                    for(String seq:SEQS)if(n.startsWith(seq+"-"))throw new IOException("Reserved test job already exists");
                }
            }
            for(String seq:SEQS)if(new File(inbox,seq).exists())throw new IOException("Reserved inbox already exists");
            // The experiment only publishes two jobs, not the entire catalog.
            staging=new File(root,"history-stage-"+UUID.randomUUID());
            if(!staging.mkdir())throw new IOException("Cannot create private stage");
            Set<String> selected=new HashSet<>();
            for(int i=0;i<SEQS.length;i++){
                final long preferred=(i==0?90:45)*RATE;
                rows.sort(Comparator.comparingLong((Row r)->Math.abs(r.h.samples-preferred)).thenComparing(r->r.id));
                boolean done=false;
                for(Row row:rows){
                    if(selected.contains(row.id))continue;
                    check.run();
                    File slot=new File(staging,SEQS[i]);
                    if(!slot.mkdir())throw new IOException("Cannot create import slot");
                    File wav=new File(slot,"working.wav");
                    try{
                        long size=row.file.length(),mtime=row.file.lastModified();
                        if(root.getUsableSpace()<row.h.samples*2+32L*1024*1024)throw new IOException("Insufficient private disk space");
                        String sourceHash=sha(row.file,check);
                        normalize(row.file,wav,row.h,check);
                        String hash=sha(wav,check);
                        if(size!=row.file.length()||mtime!=row.file.lastModified()||!sourceHash.equals(sha(row.file,check)))
                            throw new IOException("Source changed during import");
                        if(hashes.contains(hash)){
                            if(!wav.delete()||!slot.delete())throw new IOException("Cannot remove duplicate temporary copy");
                            continue;
                        }
                        JSONObject metadata=new JSONObject().put("schema",1).put("session_id",row.id)
                            .put("source_path",row.file.getPath()).put("source_size",size).put("source_mtime_ms",mtime)
                            .put("source_sha256",sourceHash).put("oem_duration_raw",row.duration)
                            .put("source_rate",row.h.rate).put("source_channels",row.h.channels)
                            .put("normalized_samples",row.h.samples).put("normalized_sha256",hash)
                            .put("queue_sequence",SEQS[i]).put("converter","pcm16_integer_box_v1");
                        write(new File(slot,"history-source.json"),metadata);
                        selected.add(row.id);hashes.add(hash);records.put(metadata);done=true;break;
                    }catch(Exception ex){throw ex;}
                }
                if(!done)throw new IOException("No distinct unqueued PCM recording for slot");
            }
            check.run();
            for(String seq:SEQS){
                if(!new File(staging,seq).renameTo(new File(inbox,seq)))throw new IOException("Cannot publish "+seq);
            }
            report.put("status","submitted").put("source_unchanged",true).put("conversion_on_device",true);
        }catch(Exception e){report.put("error",e.toString());}
        finally{
            if(staging!=null)removeStage(staging);
            write(reportFile,report);
        }
    }
    // v0.15: explicit selections from the OEM list. No automatic catalog-wide import.
    static final class Entry {
        final String id,title,path,language;final long duration,size,mtime;
        Entry(String i,String t,String p,String l,long d,long s,long m){id=i;title=t;path=p;language=l;duration=d;size=s;mtime=m;}
    }
    static List<Entry> catalog(Context context)throws Exception{return catalog(context,false);}
    static List<Entry> catalogAuto(Context context)throws Exception{return catalog(context,true);}
    static Set<String> allSessionIds(Context context)throws Exception{
        Set<String> ids=new TreeSet<>();
        File file=context.getDatabasePath("b1pro.db");
        if(!file.isFile())throw new IOException("OEM database absent");
        try(SQLiteDatabase db=SQLiteDatabase.openDatabase(file.getPath(),null,SQLiteDatabase.OPEN_READONLY|SQLiteDatabase.NO_LOCALIZED_COLLATORS)){
            if(!db.isReadOnly())throw new IOException("DB not read-only");
            try(Cursor c=db.rawQuery("SELECT sessionId FROM session LIMIT 10001",null)){
                int n=0;while(c.moveToNext()){
                    if(++n>10000)throw new IOException("Baseline exceeds limit");
                    String id=c.getString(0);if(id!=null&&id.matches("[0-9]{1,20}"))ids.add(id);
                }
            }
        }
        return ids;
    }
    static String identity(Entry e)throws Exception{
        MessageDigest d=MessageDigest.getInstance("SHA-256");
        byte[] digest=d.digest((e.id+"\n"+e.path+"\n"+e.size+"\n"+e.mtime).getBytes("UTF-8"));
        StringBuilder b=new StringBuilder();for(byte x:digest)b.append(String.format(Locale.US,"%02x",x&255));return b.toString();
    }
    static boolean same(Entry a,Entry b){return a!=null&&b!=null&&a.id.equals(b.id)&&a.path.equals(b.path)&&a.size==b.size&&a.mtime==b.mtime;}
    private static List<Entry> catalog(Context context,boolean auto)throws Exception{
        File base=Environment.getExternalStorageDirectory().getCanonicalFile();
        File dbFile=context.getDatabasePath("b1pro.db");
        if(!dbFile.isFile())throw new IOException("OEM database absent");
        Map<String,Entry> rows=new LinkedHashMap<>();Set<String> ambiguous=new HashSet<>();
        try(SQLiteDatabase db=SQLiteDatabase.openDatabase(dbFile.getPath(),null,SQLiteDatabase.OPEN_READONLY|SQLiteDatabase.NO_LOCALIZED_COLLATORS)){
            if(!db.isReadOnly())throw new IOException("DB not read-only");
            try(Cursor c=db.rawQuery("SELECT sessionId,title,recognizePath,sourceLanguage,audioDuration FROM session WHERE inTrash=0 AND recognizePath IS NOT NULL"+(auto?" AND sessionType='Shorthand'":"")+" ORDER BY createStamp DESC LIMIT 1001",null)){
                int count=0;
                while(c.moveToNext()){
                    if(++count>1000)throw new IOException("Catalog exceeds experimental limit");
                    String id=c.getString(0),path=c.getString(2);
                    if(id==null||!id.matches("-?[0-9]{1,20}")||path==null||!path.startsWith("/"))continue;
                    File f=new File(path).getCanonicalFile();String prefix=base.getPath()+File.separator;
                    if(!f.getPath().startsWith(prefix)||!f.getPath().substring(prefix.length()).matches(PATH_PATTERN)||!f.isFile())continue;
                    if(rows.containsKey(id)){ambiguous.add(id);continue;}
                    String title=c.getString(1);
                    rows.put(id,new Entry(id,title==null||title.trim().isEmpty()?f.getName():title,f.getPath(),c.getString(3),c.getLong(4),f.length(),f.lastModified()));
                }
            }
        }
        for(String id:ambiguous)rows.remove(id);
        return new ArrayList<>(rows.values());
    }
    static JSONObject readJson(File f)throws Exception{
        // UI may read while a worker is committing an AtomicFile. Never invoke
        // AtomicFile.openRead here: on Android 8 it can restore a backup.
        File bak=new File(f.getPath()+".bak");
        for(int tries=0;tries<3;tries++){
            File chosen=bak.isFile()?bak:f;
            if(!chosen.isFile())return null;
            try(InputStream in=new FileInputStream(chosen);ByteArrayOutputStream bytes=new ByteArrayOutputStream()){
                byte[] b=new byte[8192];int n;
                while((n=in.read(b))!=-1){if(bytes.size()+n>24*1024*1024)throw new IOException("Metadata too large");bytes.write(b,0,n);}
                return new JSONObject(bytes.toString("UTF-8"));
            }catch(FileNotFoundException|JSONException race){Thread.sleep(20);}
        }
        throw new IOException("Metadata currently being written; refresh");
    }
    static File associated(File root,Entry e)throws Exception{
        File best=null;long latest=-1;
        for(String folder:new String[]{"jobs","inbox"}){
            File[] dirs=new File(root,folder).listFiles();if(dirs==null)continue;
            for(File d:dirs){
                if(!d.getName().matches("[0-9]{12}(-[a-f0-9]{64})?"))continue;
                JSONObject m=readJson(new File(d,"history-source.json"));
                if(m!=null&&e.id.equals(m.optString("session_id"))&&e.path.equals(m.optString("source_path"))
                        &&e.size==m.optLong("source_size")&&e.mtime==m.optLong("source_mtime_ms")){
                    long seq=Long.parseLong(d.getName().substring(0,12));
                    if(seq>latest){latest=seq;best=d;}
                }
            }
        }
        return best;
    }
    static void submit(Context context,File root,List<String> ids,Check check)throws Exception{
        submit(context,root,ids,null,check);
    }
    static void submit(Context context,File root,List<String> ids,Entry expected,Check check)throws Exception{
        if(ids.isEmpty()||ids.size()>5)throw new IOException("Select 1-5 recordings");
        Map<String,Entry> rows=new HashMap<>();for(Entry e:catalog(context))rows.put(e.id,e);
        long seq=0;Set<String> hashes=new HashSet<>();
        for(String folder:new String[]{"jobs","duplicates","inbox"}){
            File[] dirs=new File(root,folder).listFiles();if(dirs==null)throw new IOException("Queue missing");
            for(File d:dirs){
                String n=d.getName();if(!n.matches("[0-9]{12}(-[a-f0-9]{64})?"))continue;
                seq=Math.max(seq,Long.parseLong(n.substring(0,12)));
                if(n.length()>12)hashes.add(n.substring(13));
                else {JSONObject m=readJson(new File(d,"history-source.json"));if(m!=null)hashes.add(m.optString("normalized_sha256"));}
            }
        }
        JSONArray results=new JSONArray();
        for(String id:new LinkedHashSet<>(ids)){
            JSONObject result=new JSONObject().put("session_id",id);results.put(result);
            File stage=null;
            try{
                check.run();
                Entry e=rows.get(id);if(e==null)throw new IOException("Recording missing or in trash");
                if(expected!=null&&(!e.id.equals(expected.id)||!e.path.equals(expected.path)||e.size!=expected.size||e.mtime!=expected.mtime))
                    throw new IOException("Original detail recording changed; reopen detail");
                if(e.language!=null&&!e.language.isEmpty()&&!e.language.toLowerCase(Locale.ROOT).startsWith("zh"))
                    throw new IOException("This experimental build supports Chinese recordings only");
                File old=associated(root,e);
                if(old!=null){result.put("status","already_submitted");continue;}
                File f=new File(e.path);Header h=Header.read(f);
                if(h.samples<1||h.samples>6L*3600*RATE)throw new IOException("Unsupported duration");
                if(root.getUsableSpace()<h.samples*2+32L*1024*1024)throw new IOException("Insufficient private disk space");
                if(f.length()!=e.size||f.lastModified()!=e.mtime)throw new IOException("Source changed");
                if(++seq>999999999999L)throw new IOException("Sequence exhausted");
                String number=String.format(Locale.US,"%012d",seq);
                stage=new File(root,"history-stage-"+UUID.randomUUID());if(!stage.mkdir())throw new IOException("Stage mkdir failed");
                File wav=new File(stage,"working.wav");
                String sourceHash=sha(f,check);normalize(f,wav,h,check);String hash=sha(wav,check);
                if(e.size!=f.length()||e.mtime!=f.lastModified()||!sourceHash.equals(sha(f,check)))throw new IOException("Source changed");
                if(hashes.contains(hash)){result.put("status","duplicate_audio");continue;}
                // Recheck the record still exists outside trash before publishing.
                boolean valid=false;
                for(Entry fresh:catalog(context))if(fresh.id.equals(id)&&fresh.path.equals(e.path)&&fresh.size==e.size&&fresh.mtime==e.mtime)valid=true;
                if(!valid)throw new IOException("Recording no longer eligible");
                JSONObject meta=new JSONObject().put("schema",1).put("session_id",id).put("source_path",e.path)
                    .put("source_size",e.size).put("source_mtime_ms",e.mtime).put("source_sha256",sourceHash)
                    .put("source_rate",h.rate).put("source_channels",h.channels).put("normalized_samples",h.samples)
                    .put("normalized_sha256",hash).put("queue_sequence",number).put("converter","pcm16_integer_box_v1");
                write(new File(stage,"history-source.json"),meta);
                check.run();
                if(!stage.renameTo(new File(new File(root,"inbox"),number)))throw new IOException("Publish failed");
                stage=null;hashes.add(hash);result.put("status","submitted").put("queue_sequence",number).put("normalized_sha256",hash);
            }catch(Exception ex){result.put("status","error").put("error",ex.toString());}
            finally{if(stage!=null)removeStage(stage);}
        }
        write(new File(root,"history-v15-last-submit.json"),new JSONObject().put("records",results));
    }
    private static void removeStage(File dir){
        File[] entries=dir.listFiles();
        if(entries!=null)for(File f:entries){if(f.isDirectory())removeStage(f);else f.delete();}
        dir.delete();
    }
    private static final class Row{
        final String id,duration;final File file;final Header h;
        Row(String i,File f,String d,Header x){id=i;file=f;duration=d;h=x;}
    }
    private static final class Header{
        final int rate,channels;final long offset,frames,samples;
        Header(int r,int c,long o,long f){rate=r;channels=c;offset=o;frames=f;samples=f/(r/RATE);}
        static Header read(File file)throws IOException{
            try(RandomAccessFile f=new RandomAccessFile(file,"r")){
                if(f.length()<44||!"RIFF".equals(four(f)))throw new IOException("Not RIFF");
                long limit=8+u32(f);
                if(limit>f.length()||!"WAVE".equals(four(f)))throw new IOException("Invalid RIFF");
                int rate=0,channels=0,align=0;long offset=-1,data=-1;
                while(f.getFilePointer()+8<=limit){
                    String tag=four(f);long n=u32(f),pos=f.getFilePointer(),next=pos+n+(n&1);
                    if(next>limit)throw new IOException("Truncated WAV");
                    if("fmt ".equals(tag)){
                        if(n<16||rate!=0)throw new IOException("Invalid fmt");
                        int enc=u16(f);channels=u16(f);long r=u32(f),byteRate=u32(f);align=u16(f);int bits=u16(f);
                        if(enc!=1||(channels!=1&&channels!=2)||(r!=16000&&r!=32000&&r!=48000)
                                ||bits!=16||align!=channels*2||byteRate!=r*align)throw new IOException("Unsupported PCM format");
                        rate=(int)r;
                    }else if("data".equals(tag)){
                        if(offset>=0)throw new IOException("Multiple data chunks");offset=pos;data=n;
                    }
                    f.seek(next);
                }
                if(rate==0||offset<0||data<=0||data%align!=0)throw new IOException("Missing PCM");
                if((data/align)%(rate/RATE)!=0)throw new IOException("Non-integral downsample tail; unsupported in this PoC");
                return new Header(rate,channels,offset,data/align);
            }
        }
    }
    private static String four(RandomAccessFile f)throws IOException{byte[] b=new byte[4];f.readFully(b);return new String(b,"US-ASCII");}
    private static int u16(RandomAccessFile f)throws IOException{return f.readUnsignedByte()|(f.readUnsignedByte()<<8);}
    private static long u32(RandomAccessFile f)throws IOException{return u16(f)|((long)u16(f)<<16);}
    private static void le16(OutputStream o,int n)throws IOException{o.write(n&255);o.write((n>>>8)&255);}
    private static void le32(OutputStream o,long n)throws IOException{le16(o,(int)n);le16(o,(int)(n>>>16));}
    private static void normalize(File source,File target,Header h,Check check)throws Exception{
        Header fresh=Header.read(source);
        if(fresh.rate!=h.rate||fresh.channels!=h.channels||fresh.offset!=h.offset||fresh.frames!=h.frames)throw new IOException("Source header changed");
        int factor=h.rate/RATE,group=factor*h.channels*2;
        byte[] input=new byte[4096*group],output=new byte[8192];
        try(RandomAccessFile in=new RandomAccessFile(source,"r");FileOutputStream raw=new FileOutputStream(target);
            BufferedOutputStream out=new BufferedOutputStream(raw,65536)){
            out.write("RIFF".getBytes("US-ASCII"));le32(out,36+h.samples*2);
            out.write("WAVEfmt ".getBytes("US-ASCII"));le32(out,16);le16(out,1);le16(out,1);
            le32(out,RATE);le32(out,RATE*2);le16(out,2);le16(out,16);
            out.write("data".getBytes("US-ASCII"));le32(out,h.samples*2);
            in.seek(h.offset);
            long remain=h.samples;
            while(remain>0){
                check.run();
                int n=(int)Math.min(4096,remain);
                in.readFully(input,0,n*group);
                for(int j=0;j<n;j++){
                    int sum=0,off=j*group;
                    for(int k=0;k<group;k+=2)sum+=(short)((input[off+k]&255)|(input[off+k+1]<<8));
                    int v=sum/(factor*h.channels);output[2*j]=(byte)v;output[2*j+1]=(byte)(v>>8);
                }
                out.write(output,0,n*2);remain-=n;
            }
            out.flush();raw.getFD().sync();
        }
        if(target.length()!=44+h.samples*2)throw new IOException("Normalized length mismatch");
    }
    private static String sha(File f,Check check)throws Exception{
        MessageDigest d=MessageDigest.getInstance("SHA-256");
        try(InputStream in=new BufferedInputStream(new FileInputStream(f))){
            byte[] b=new byte[65536];int n;
            while((n=in.read(b))!=-1){check.run();d.update(b,0,n);}
        }
        StringBuilder s=new StringBuilder();
        for(byte b:d.digest())s.append(String.format(Locale.US,"%02x",b&255));
        return s.toString();
    }
    private static void write(File file,JSONObject o)throws Exception{
        AtomicFile a=new AtomicFile(file);FileOutputStream out=a.startWrite();
        try{out.write(o.toString().getBytes("UTF-8"));a.finishWrite(out);}
        catch(Exception e){a.failWrite(out);throw e;}
    }
}
