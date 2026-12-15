package org.sogoupromise.asrpoc;

import android.content.Context;
import android.net.LocalSocket;
import android.net.LocalSocketAddress;
import android.util.AtomicFile;
import org.json.*;
import java.io.*;
import java.security.MessageDigest;
import java.util.*;

/** One new recording only, no network upload in this experimental build. */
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
    private static JSONObject reply(InputStream in)throws Exception{
        ByteArrayOutputStream b=new ByteArrayOutputStream();int x;
        while((x=in.read())!=-1&&x!='\n'){if(b.size()>=4096)throw new IOException("Spool reply too large");b.write(x);}
        if(x!='\n')throw new IOException("Spool reply truncated");
        JSONObject o=new JSONObject(b.toString("UTF-8"));
        if(!o.optBoolean("ok")||!o.optString("record_id").matches("[a-f0-9]{64}"))throw new IOException("Spool refused");
        return o;
    }
    private static String send(Context c,HistoryImport.Entry e,File source,JSONObject offer,byte[] text,AutoDispatch.Guard guard)throws Exception{
        try(LocalSocket s=new LocalSocket()){
            s.connect(new LocalSocketAddress("org.sogoupromise.agent.spool.v19",LocalSocketAddress.Namespace.ABSTRACT));
            s.setSoTimeout(10000);
            if(s.getPeerCredentials().getUid()!=65534)throw new IOException("Unexpected spool peer");
            OutputStream out=s.getOutputStream();InputStream in=s.getInputStream();
            out.write((offer.toString()+"\n").getBytes("UTF-8"));out.flush();
            JSONObject start=reply(in);String record=start.getString("record_id");
            if("staged".equals(start.optString("phase")))return record;
            if(!"send".equals(start.optString("phase")))throw new IOException("Unexpected spool phase");
            try(InputStream audio=new FileInputStream(source)){
                byte[] buffer=new byte[65536];long left=e.size;
                while(left>0){guard.check();int n=audio.read(buffer,0,(int)Math.min(left,buffer.length));if(n<0)throw new EOFException();out.write(buffer,0,n);left-=n;}
                if(audio.read()!=-1)throw new IOException("Source grew");
            }
            for(int p=0;p<text.length;){guard.check();int n=Math.min(65536,text.length-p);out.write(text,p,n);p+=n;}
            guard.check();
            if(source.length()!=e.size||source.lastModified()!=e.mtime)throw new IOException("Source changed");
            boolean present=false;
            for(HistoryImport.Entry fresh:HistoryImport.catalogAuto(c))if(HistoryImport.same(e,fresh))present=true;
            if(!present)throw new IOException("Recording removed");
            guard.check();out.write(1);out.flush();
            JSONObject done=reply(in);if(!"staged".equals(done.optString("phase"))||!record.equals(done.getString("record_id")))throw new IOException("Spool commit mismatch");
            return record;
        }
    }
}
