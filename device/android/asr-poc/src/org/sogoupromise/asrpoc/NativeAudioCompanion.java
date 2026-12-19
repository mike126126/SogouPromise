package org.sogoupromise.asrpoc;

import android.content.Context;
import android.net.LocalSocket;
import android.net.LocalSocketAddress;
import java.util.concurrent.atomic.AtomicLong;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.*;
import java.security.MessageDigest;
import java.util.*;

/** Add a missing original format only for an existing verified receipt.
 * No new recording IDs, no new ASR job, no scan/upload of unbound history. */
final class NativeAudioCompanion {
    private static int cursor;
    private static final AtomicLong epoch=new AtomicLong();
    private static long seenEpoch=-1;
    private static final Map<String,Integer> checked=new HashMap<>();
    static void trigger(){epoch.incrementAndGet();}
    // Query the local Agent once; never issue a per-file IPC for an unsynced catalog.
    private static JSONObject receiptList(AutoDispatch.Guard guard)throws Exception{
        guard.check();
        try(LocalSocket s=new LocalSocket()){
            s.connect(new LocalSocketAddress("org.sogoupromise.agent.companion.v1",LocalSocketAddress.Namespace.ABSTRACT));
            s.setSoTimeout(10000);
            if(s.getPeerCredentials().getUid()!=65534)throw new IOException("Unexpected companion peer");
            OutputStream out=s.getOutputStream();InputStream in=s.getInputStream();
            out.write("{\"list\":true}\n".getBytes("UTF-8"));out.flush();
            if(in.read()!=2)throw new IOException("Receipt list deferred");
            guard.check();out.write(1);out.flush();
            if(in.read()!=1)throw new IOException("Receipt list interrupted");
            ByteArrayOutputStream reply=new ByteArrayOutputStream();byte[] buf=new byte[2048];int n;
            while((n=in.read(buf))!=-1){if(reply.size()+n>16384)throw new IOException("Invalid receipt list");reply.write(buf,0,n);}
            guard.check();JSONObject result=new JSONObject(reply.toString("UTF-8"));
            if(!result.optBoolean("ok")||!result.optString("binding").matches("[a-f0-9]{64}"))throw new IOException("Invalid receipt binding");
            return result;
        }
    }
    private static String sha(File f,AutoDispatch.Guard guard)throws Exception{
        MessageDigest d=MessageDigest.getInstance("SHA-256");
        try(InputStream in=new FileInputStream(f)){byte[] buf=new byte[65536];int n;
            while((n=in.read(buf))!=-1){guard.check();d.update(buf,0,n);}}
        StringBuilder hex=new StringBuilder();for(byte b:d.digest())hex.append(String.format(Locale.ROOT,"%02x",b&255));return hex.toString();
    }
    private static JSONObject request(HistoryImport.Entry e,String binding,File file,AutoDispatch.Guard guard)throws Exception{
        String record=CloudSpool.recordId(e);
        JSONObject req=new JSONObject().put("record_id",record).put("binding",binding);
        long size=0,modified=0;
        if(file!=null){
            size=file.length();modified=file.lastModified();
            if(size<=44||size>64L*1024*1024||System.currentTimeMillis()-modified<6000)throw new IOException("Companion not stable");
            String format=file.getName().endsWith(".mp3")?"mp3":"wav";
            req.put("format",format).put("name",file.getName()).put("size",size).put("sha256",sha(file,guard));
            if(size!=file.length()||modified!=file.lastModified())throw new IOException("Companion changed");
        }
        guard.check();
        try(LocalSocket s=new LocalSocket()){
            s.connect(new LocalSocketAddress("org.sogoupromise.agent.companion.v1",LocalSocketAddress.Namespace.ABSTRACT));
            s.setSoTimeout(10000);
            if(s.getPeerCredentials().getUid()!=65534)throw new IOException("Unexpected companion peer");
            OutputStream out=s.getOutputStream();InputStream in=s.getInputStream();
            out.write((req.toString()+"\n").getBytes("UTF-8"));out.flush();
            if(in.read()!=2)throw new IOException("Companion deferred");
            if(file!=null){
                try(InputStream src=new FileInputStream(file)){byte[] buf=new byte[65536];long left=size;
                    while(left>0){guard.check();int n=src.read(buf,0,(int)Math.min(left,buf.length));if(n<=0)throw new EOFException();out.write(buf,0,n);left-=n;}}
                if(size!=file.length()||modified!=file.lastModified())throw new IOException("Companion changed");
            }
            File wav=new File(e.path);
            if(!wav.isFile()||wav.length()!=e.size||wav.lastModified()!=e.mtime)throw new IOException("Parent identity changed");
            guard.check();out.write(1);out.flush();
            for(;;){
                int code=in.read();
                if(code==0){guard.check();out.write(1);out.flush();continue;}
                if(code!=1)throw new IOException("Companion interrupted");
                ByteArrayOutputStream reply=new ByteArrayOutputStream();byte[] buf=new byte[2048];int n;
                while((n=in.read(buf))!=-1){if(reply.size()+n>16384)throw new IOException("Invalid companion response");reply.write(buf,0,n);}
                JSONObject result=new JSONObject(reply.toString("UTF-8"));guard.check();
                if(!result.optBoolean("ok"))throw new IOException("Companion not confirmed");
                JSONObject plan=result.getJSONObject("plan");if(!record.equals(plan.optString("record_id")))throw new IOException("Companion record mismatch");
                return plan;
            }
        }
    }
    static boolean reconcile(Context c,AutoDispatch.Guard guard)throws Exception{
        if(!CloudSpool.enabled())return false;
        long current=epoch.get();if(seenEpoch!=current){checked.clear();seenEpoch=current;cursor=0;}
        JSONObject list=receiptList(guard);
        String binding=list.getString("binding");
        JSONArray ids=list.optJSONArray("records");Set<String> allowed=new HashSet<>();
        if(ids!=null){if(ids.length()>129)throw new IOException("Receipt list limit");for(int i=0;i<ids.length();i++){String id=ids.getString(i);if(!id.matches("[a-f0-9]{64}"))throw new IOException("Invalid receipt ID");allowed.add(id);}}
        if(allowed.isEmpty())return false;
        List<HistoryImport.Entry> entries=HistoryImport.catalogAuto(c);
        if(entries.isEmpty())return false;
        int start=Math.floorMod(cursor,entries.size());
        for(int i=0;i<entries.size();i++){
            guard.check();HistoryImport.Entry e=entries.get((start+i)%entries.size());
            if(e.size<=44||e.size>64L*1024*1024)continue;
            String id=CloudSpool.recordId(e);if(!allowed.contains(id))continue;
            String key=binding+":"+id;int attempts=checked.getOrDefault(key,0);if(attempts>=3)continue;
            cursor=(start+i+1)%entries.size();checked.put(key,attempts+1);
            try{
                JSONObject plan=request(e,binding,null,guard);
                String wanted=plan.optString("wanted");if(wanted.isEmpty()||plan.optBoolean("verified")){checked.put(key,3);return true;}
                File wav=new File(e.path).getCanonicalFile();
                if(!wav.getPath().equals(e.path)||!wav.getName().endsWith(".wav"))return true;
                int owners=0;for(HistoryImport.Entry row:entries)if(row.path.equals(e.path))owners++;
                if(owners!=1)return true;
                File original;
                if("wav".equals(wanted))original=wav;
                else if("mp3".equals(wanted)){
                    original=RecordingAudio.preferred(wav,System.currentTimeMillis());
                    if(original==null||original.equals(wav))return true;
                }else return true;
                JSONObject done=request(e,binding,original,guard);
                if(!done.optBoolean("verified"))throw new IOException("Companion receipt missing");
                checked.put(key,3);
            }catch(Exception ignored){}
            return true;
        }
        // A later idle reconciliation rechecks policy; never keep the CPU
        // awake just to scan every historical file continuously.
        return false;
    }
}
