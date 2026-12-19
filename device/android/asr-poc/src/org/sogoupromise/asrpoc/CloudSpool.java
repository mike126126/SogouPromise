package org.sogoupromise.asrpoc;

import android.content.Context;
import android.net.LocalSocket;
import android.net.LocalSocketAddress;
import android.util.AtomicFile;
import org.json.*;
import java.io.*;
import java.security.MessageDigest;
import java.util.*;

/** Private staging for confirmed local transcripts. Original OEM assets are read-only. */
final class CloudSpool {
    private static final long MAX=64L*1024*1024;
    private static String hex(byte[] b){
        StringBuilder s=new StringBuilder();for(byte x:b)s.append(String.format(Locale.US,"%02x",x&255));return s.toString();
    }
    private static String sha(byte[] b)throws Exception{return hex(MessageDigest.getInstance("SHA-256").digest(b));}
    private static String sha(File f,AutoDispatch.Guard guard)throws Exception{
        MessageDigest d=MessageDigest.getInstance("SHA-256");
        try(InputStream in=new FileInputStream(f)){
            byte[] b=new byte[65536];int n;
            while((n=in.read(b))!=-1){guard.check();d.update(b,0,n);}
        }
        return hex(d.digest());
    }
    private static void write(File f,JSONObject v)throws Exception{
        AtomicFile a=new AtomicFile(f);FileOutputStream out=a.startWrite();
        try{out.write(v.toString().getBytes("UTF-8"));a.finishWrite(out);}catch(Exception e){a.failWrite(out);throw e;}
    }
    static void baseline(Context c,AutoDispatch.Guard guard)throws Exception{
        File dir=AutoDispatch.privateDir(c);
        if(!new File(dir,"spool-v19-enabled").isFile())return;
        File f=new File(dir,"spool-v19-baseline.json");
        if(f.isFile()||new File(f.getPath()+".bak").isFile())return;
        guard.check();Set<String> ids=HistoryImport.allSessionIds(c);Thread.sleep(1000);guard.check();
        if(!ids.equals(HistoryImport.allSessionIds(c)))throw new IOException("Spool baseline changing");
        write(f,new JSONObject().put("schema",1).put("ids",new JSONArray(ids)));
    }
    static void reconcile(Context c,File queue,AutoDispatch.Guard guard)throws Exception{
        File dir=AutoDispatch.privateDir(c);
        if(!new File(dir,"spool-v19-enabled").isFile()||new File(dir,"spool-v19-report.json").isFile())return;
        JSONObject b=HistoryImport.readJson(new File(dir,"spool-v19-baseline.json"));if(b==null||b.getInt("schema")!=1)return;
        Set<String> excluded=new HashSet<>();JSONArray a=b.getJSONArray("ids");for(int i=0;i<a.length();i++)excluded.add(a.getString(i));
        JSONObject state=AgentProbe.request(new JSONObject().put("op","status"));
        for(HistoryImport.Entry e:HistoryImport.catalogAuto(c)){
            if(excluded.contains(e.id)||e.size<=44||e.size>MAX)continue;
            JSONObject task=AutoDispatch.find(state,e);if(task==null||!"local_done".equals(task.optString("state"))||!"local".equals(task.optString("engine")))continue;
            File job=HistoryImport.associated(queue,e);if(job==null)continue;
            JSONObject m=HistoryImport.readJson(new File(job,"history-source.json")),result=HistoryImport.readJson(new File(job,"result.json"));
            if(m==null||result==null||!"all_segments_confirmed".equals(result.optString("status"))
                ||!m.optString("normalized_sha256").matches("[a-f0-9]{64}")||!m.optString("normalized_sha256").equals(result.optString("input_sha256"))
                ||!job.getName().endsWith("-"+m.optString("normalized_sha256")))continue;
            File source=new File(e.path);
            if(!source.getName().toLowerCase(Locale.ROOT).endsWith(".wav"))continue;
            byte[] text=result.getString("transcript").getBytes("UTF-8");
            if(text.length>4*1024*1024)continue;
            guard.check();
            String hash=sha(source,guard);
            if(!hash.equals(m.optString("source_sha256"))||source.length()!=e.size||source.lastModified()!=e.mtime)throw new IOException("Source differs from ASR input");
            JSONObject offer=new JSONObject().put("id",e.id).put("fingerprint",HistoryImport.identity(e)).put("engine","local")
                .put("size",e.size).put("sha256",hash).put("text_size",text.length).put("text_sha256",sha(text));
            String record=send(c,e,source,offer,text,guard);
            write(new File(dir,"spool-v19-report.json"),new JSONObject().put("status","staged").put("session_id",e.id)
                .put("record_id",record).put("source_sha256",hash).put("source_size",e.size).put("text_sha256",sha(text))
                .put("text_size",text.length).put("network_upload",false));
            return;
        }
    }
    // Deliberately establish a fresh, stable baseline BEFORE explicit enable.
    // The already-synced v0.19.2 recording and pre-existing history are excluded.
    static void baselineAuto(Context c,AutoDispatch.Guard guard)throws Exception{
        File dir=AutoDispatch.privateDir(c);
        if(!new File(dir,"sync-v193-prepare").isFile())return;
        File f=new File(dir,"sync-v193-baseline.json");
        if(f.isFile()||new File(f.getPath()+".bak").isFile())return;
        guard.check();Set<String> ids=HistoryImport.allSessionIds(c);
        Thread.sleep(1500);guard.check();
        if(!ids.equals(HistoryImport.allSessionIds(c)))throw new IOException("Automatic sync baseline changing");
        write(f,new JSONObject().put("schema",1).put("ids",new JSONArray(ids)));
    }
    static List<HistoryImport.Entry> autoEntries(Context c)throws Exception{
        JSONObject b=HistoryImport.readJson(new File(AutoDispatch.privateDir(c),"sync-v193-baseline.json"));
        if(b==null||b.getInt("schema")!=1)return Collections.emptyList();
        Set<String> excluded=new HashSet<>();JSONArray ids=b.getJSONArray("ids");
        for(int i=0;i<ids.length();i++)excluded.add(ids.getString(i));
        List<HistoryImport.Entry> entries=new ArrayList<>();
        for(HistoryImport.Entry e:HistoryImport.catalogAuto(c)){
            if(!excluded.contains(e.id)&&e.size>44&&e.size<=MAX&&e.id.matches("[0-9]{1,20}"))entries.add(e);
        }
        return entries;
    }
    static String recordId(HistoryImport.Entry e)throws Exception{
        return sha(("android-record-v1\n"+e.id+"\n"+HistoryImport.identity(e)).getBytes("UTF-8"));
    }
    static JSONObject autoStatus(HistoryImport.Entry e)throws Exception{
        return AgentProbe.request(new JSONObject().put("op","sync_auto_record").put("id",recordId(e))).getJSONObject("sync");
    }
    static boolean enabled()throws Exception{
        return "enabled".equals(AgentProbe.request(new JSONObject().put("op","sync_auto_status")).getJSONObject("sync").optString("phase"));
    }
    // Stage at most one new record per reconciliation; previously queued
    // records never need to be hashed or copied again. Network and staging
    // remain serial and the existing OEM guard is used throughout.
    static boolean reconcileAuto(Context c,File queue,AutoDispatch.Guard guard)throws Exception{
        if(!enabled())return false;
        JSONObject state=AgentProbe.request(new JSONObject().put("op","status"));
        for(HistoryImport.Entry e:autoEntries(c)){
            guard.check();
            JSONObject task=AutoDispatch.find(state,e);
            if(task==null||!"local_done".equals(task.optString("state"))||!"local".equals(task.optString("engine")))continue;
            if(!"not_staged".equals(autoStatus(e).optString("phase")))continue;
            File job=HistoryImport.associated(queue,e);if(job==null)continue;
            JSONObject m=HistoryImport.readJson(new File(job,"history-source.json")),result=HistoryImport.readJson(new File(job,"result.json"));
            if(m==null||result==null||!"all_segments_confirmed".equals(result.optString("status"))
                ||!m.optString("normalized_sha256").matches("[a-f0-9]{64}")||!m.optString("normalized_sha256").equals(result.optString("input_sha256"))
                ||!job.getName().endsWith("-"+m.optString("normalized_sha256")))continue;
            File source=new File(e.path);
            if(!source.getName().toLowerCase(Locale.ROOT).endsWith(".wav"))continue;
            byte[] text=result.getString("transcript").getBytes("UTF-8");
            if(text.length>4*1024*1024)continue;
            // The WAV remains the ASR source and stable record identity. Only the
            // original OEM denoised companion becomes the uploaded asset.
            File chosen=RecordingAudio.preferred(source,System.currentTimeMillis());
            if(chosen==null)continue;
            long chosenSize=chosen.length(),chosenMtime=chosen.lastModified();
            if(chosenSize<=0||chosenSize>MAX)continue;
            guard.check();Thread.sleep(1500);guard.check();
            if(!chosen.isFile()||chosen.length()!=chosenSize||chosen.lastModified()!=chosenMtime)continue;
            String hash=sha(source,guard);
            if(!hash.equals(m.optString("source_sha256"))||source.length()!=e.size||source.lastModified()!=e.mtime)throw new IOException("Source differs from ASR input");
            JSONObject offer=new JSONObject().put("id",e.id).put("fingerprint",HistoryImport.identity(e)).put("engine","local")
                .put("size",e.size).put("sha256",hash).put("text_size",text.length).put("text_sha256",sha(text));
            if(!chosen.equals(source)){
                // Reject two OEM rows sharing the same source.
                int owners=0;for(HistoryImport.Entry row:HistoryImport.catalogAuto(c))if(row.path.equals(e.path))owners++;
                if(owners!=1)continue;
                String mp3Hash=sha(chosen,guard);
                if(chosen.length()!=chosenSize||chosen.lastModified()!=chosenMtime)continue;
                offer.put("format","mp3").put("size",chosenSize).put("sha256",mp3Hash);
            }
            if(!chosen.equals(RecordingAudio.preferred(source,System.currentTimeMillis())))continue;
            byte[] segments=confirmedTiming(result);
            if(segments!=null)offer.put("segments_size",segments.length).put("segments_sha256",sha(segments));
            String record=sendTo(c,e,chosen,offer,text,segments,guard,"org.sogoupromise.agent.spool.v193");
            if(!recordId(e).equals(record))throw new IOException("Unexpected automatic record identity");
            return true;
        }
        return false;
    }
    // ASR checkpoint intervals are real audio windows (not sentence-level
    // alignment). If the old result lacks valid intervals, send text only.
    static byte[] confirmedTiming(JSONObject result)throws Exception{
        JSONArray source=result.optJSONArray("segments");
        if(source==null||source.length()>10000)return null;
        JSONArray parts=new JSONArray();StringBuilder joined=new StringBuilder();long previous=-1;
        for(int i=0;i<source.length();i++){
            JSONObject v=source.getJSONObject(i);
            if(!v.optBoolean("confirmed")||!v.optBoolean("cleanup_ok"))return null;
            long start=v.optLong("start_ms",-1),end=v.optLong("end_ms",-1);
            if(start<0||start<previous||end<=start)return null;previous=end;
            String text=v.getString("text");
            if(text.isEmpty())continue;
            if(text.trim().isEmpty()||text.getBytes("UTF-8").length>32000)return null;
            if(joined.length()>0)joined.append('\n');joined.append(text);
            parts.put(new JSONObject().put("start",start/1000.0).put("speaker","").put("text",text));
        }
        if(parts.length()==0||!joined.toString().equals(result.getString("transcript")))return null;
        byte[] raw=parts.toString().getBytes("UTF-8");
        return raw.length<=4*1024*1024?raw:null;
    }
    private static JSONObject reply(InputStream in)throws Exception{
        ByteArrayOutputStream b=new ByteArrayOutputStream();int x;
        while((x=in.read())!=-1&&x!='\n'){if(b.size()>=4096)throw new IOException("Spool reply too large");b.write(x);}
        if(x!='\n')throw new IOException("Spool reply truncated");
        JSONObject o=new JSONObject(b.toString("UTF-8"));
        if(!o.optBoolean("ok")||!o.optString("record_id").matches("[a-f0-9]{64}"))throw new IOException("Spool refused");
        return o;
    }
    private static String send(Context c,HistoryImport.Entry e,File source,JSONObject offer,byte[] text,AutoDispatch.Guard guard)throws Exception{
        return sendTo(c,e,source,offer,text,null,guard,"org.sogoupromise.agent.spool.v19");
    }
    private static String sendTo(Context c,HistoryImport.Entry e,File source,JSONObject offer,byte[] text,byte[] segments,AutoDispatch.Guard guard,String socket)throws Exception{
        long audioSize=offer.getLong("size"),audioMtime=source.lastModified();
        if(source.length()!=audioSize)throw new IOException("Source changed");
        try(LocalSocket s=new LocalSocket()){
            s.connect(new LocalSocketAddress(socket,LocalSocketAddress.Namespace.ABSTRACT));
            s.setSoTimeout(10000);
            if(s.getPeerCredentials().getUid()!=65534)throw new IOException("Unexpected spool peer");
            OutputStream out=s.getOutputStream();InputStream in=s.getInputStream();
            out.write((offer.toString()+"\n").getBytes("UTF-8"));out.flush();
            JSONObject start=reply(in);String record=start.getString("record_id");
            if("staged".equals(start.optString("phase"))||("org.sogoupromise.agent.spool.v193".equals(socket)&&"done".equals(start.optString("phase"))))return record;
            if(!"send".equals(start.optString("phase")))throw new IOException("Unexpected spool phase");
            try(InputStream audio=new FileInputStream(source)){
                byte[] buffer=new byte[65536];long left=audioSize;
                while(left>0){guard.check();int n=audio.read(buffer,0,(int)Math.min(left,buffer.length));if(n<0)throw new EOFException();out.write(buffer,0,n);left-=n;}
                if(audio.read()!=-1)throw new IOException("Source grew");
            }
            for(int p=0;p<text.length;){guard.check();int n=Math.min(65536,text.length-p);out.write(text,p,n);p+=n;}
            if(segments!=null)for(int p=0;p<segments.length;){guard.check();int n=Math.min(65536,segments.length-p);out.write(segments,p,n);p+=n;}
            guard.check();
            if(source.length()!=audioSize||source.lastModified()!=audioMtime)throw new IOException("Source changed");
            File original=new File(e.path);if(!original.isFile()||original.length()!=e.size||original.lastModified()!=e.mtime)throw new IOException("ASR source changed");
            boolean present=false;
            for(HistoryImport.Entry fresh:HistoryImport.catalogAuto(c))if(HistoryImport.same(e,fresh))present=true;
            if(!present)throw new IOException("Recording removed");
            guard.check();out.write(1);out.flush();
            JSONObject done=reply(in);if(!"staged".equals(done.optString("phase"))||!record.equals(done.getString("record_id")))throw new IOException("Spool commit mismatch");
            return record;
        }
    }
}
