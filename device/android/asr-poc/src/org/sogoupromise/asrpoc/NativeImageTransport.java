package org.sogoupromise.asrpoc;

import android.net.LocalSocket;
import android.net.LocalSocketAddress;
import android.os.Environment;
import android.os.Looper;
import org.json.*;
import java.io.*;
import java.security.MessageDigest;
import java.util.*;

/** Explicit extraction only. No scanning, automatic upload or OEM DB writes.
 * Call from a worker after the original Extract Text click is verified. */
final class NativeImageTransport {
    private static final int MAX=8*1024*1024;
    private static String stable(String kind,String id)throws Exception{
        byte[] bytes=MessageDigest.getInstance("SHA-256").digest(("sogoupromise-image-v1\n"+kind+"\n"+id).getBytes("UTF-8"));
        StringBuilder out=new StringBuilder();
        for(byte b:bytes)out.append(String.format(Locale.ROOT,"%02x",b&255));
        return out.toString();
    }
    static String documentId(String groupId)throws Exception{
        if(groupId==null||groupId.isEmpty()||groupId.length()>512)throw new IOException("Invalid document identity");
        return stable("document",groupId);
    }
    private static JSONObject page(NativeImageManifest.Page p)throws Exception{
        return new JSONObject().put("page_id",stable("page",p.id)).put("ordinal",p.ordinal)
            .put("relative_path",p.relativePath).put("size",p.size).put("sha256",p.sha256);
    }
    private static JSONObject request(String op,String id,String binding)throws Exception{
        JSONObject r=new JSONObject().put("op",op).put("document_id",id);
        if(binding!=null&&!binding.isEmpty())r.put("binding",binding);
        return r;
    }
    static JSONObject extract(NativeImageManifest m,AutoDispatch.Guard guard)throws Exception{
        return transfer(m,null,null,guard);
    }
    static JSONObject recording(NativeImageManifest m,HistoryImport.Entry entry,String binding,AutoDispatch.Guard guard)throws Exception{
        if(entry==null||m.sessionId!=Long.parseLong(entry.id))throw new IOException("Recording ownership mismatch");
        if(binding==null||!binding.matches("[a-f0-9]{64}"))throw new IOException("Verified parent binding required");
        return transfer(m,CloudSpool.recordId(entry),binding,guard);
    }
    private static JSONObject transfer(NativeImageManifest m,String record,String expectedBinding,AutoDispatch.Guard guard)throws Exception{
        if(Looper.myLooper()==Looper.getMainLooper())throw new IOException("Image extraction on main thread");
        String id=documentId(m.groupId);boolean recording=record!=null;
        JSONArray marks=new JSONArray();
        JSONArray pages=new JSONArray();long total=0;
        for(NativeImageManifest.Page p:m.pages){
            if(!OemImagePath.validRelative(p.relativePath,recording))throw new IOException("Image type mismatch");
            if(recording){if(p.markTime<0)throw new IOException("Native image mark unknown");marks.put(p.markTime);}
            total+=p.size;if(total>128L*1024*1024)throw new IOException("Document exceeds upload limit");
            pages.put(page(p));
        }
        JSONObject register=request("register",id,expectedBinding).put("title",m.title).put("pages",pages);
        if(recording)register.put("record_id",record).put("native_marks",marks);
        JSONObject reply=call(register,null,guard);
        String binding=reply.getString("binding");
        JSONObject result=reply.getJSONObject("result");
        Set<Integer> stored=new HashSet<>();
        JSONArray done=result.getJSONArray("stored_pages");
        for(int i=0;i<done.length();i++)stored.add(done.getInt(i));
        for(NativeImageManifest.Page p:m.pages){
            if(stored.contains(p.ordinal))continue;
            guard.check();
            JSONObject req=request("page",id,binding).put("page",page(p));
            if(recording)req.put("record_id",record);
            reply=call(req,p,guard);
            result=reply.getJSONObject("result");
        }
        return result;
    }
    static JSONObject detail(String groupId,boolean full,AutoDispatch.Guard guard)throws Exception{
        return call(request(full?"detail":"status",documentId(groupId),null),null,guard).getJSONObject("result");
    }
    static JSONObject deleteCloud(String groupId,AutoDispatch.Guard guard)throws Exception{
        return call(request("delete_cloud",documentId(groupId),null),null,guard).getJSONObject("result");
    }
    static JSONObject retry(String groupId,AutoDispatch.Guard guard)throws Exception{
        return call(request("retry",documentId(groupId),null),null,guard).getJSONObject("result");
    }
    private static JSONObject readReply(InputStream in)throws Exception{
        ByteArrayOutputStream b=new ByteArrayOutputStream();byte[] buf=new byte[8192];int n;
        while((n=in.read(buf))!=-1){if(b.size()+n>MAX+4096)throw new IOException("Image response too large");b.write(buf,0,n);}
        return new JSONObject(b.toString("UTF-8"));
    }
    private static JSONObject call(JSONObject request,NativeImageManifest.Page page,AutoDispatch.Guard guard)throws Exception{
        if(Looper.myLooper()==Looper.getMainLooper())throw new IOException("Image request on main thread");
        guard.check();
        try(LocalSocket s=new LocalSocket()){
            s.connect(new LocalSocketAddress("org.sogoupromise.agent.images.v1",LocalSocketAddress.Namespace.ABSTRACT));
            s.setSoTimeout(10000);
            if(s.getPeerCredentials().getUid()!=65534)throw new IOException("Unexpected image agent");
            InputStream in=s.getInputStream();OutputStream out=s.getOutputStream();
            byte[] header=(request.toString()+"\n").getBytes("UTF-8");
            if(header.length>=128*1024)throw new IOException("Image manifest too large");
            out.write(header);out.flush();
            int code=in.read();
            if(code==1){readReply(in);throw new IOException("Image agent busy or binding unavailable");}
            if(code!=2)throw new IOException("Image agent unavailable");
            if(page!=null){
                File base=Environment.getExternalStorageDirectory().getCanonicalFile();
                File source=new File(base,page.relativePath).getCanonicalFile();
                if(!page.relativePath.equals(OemImagePath.relative(base,source,request.has("record_id")))||
                    !source.isFile()||source.length()!=page.size||source.lastModified()!=page.mtime)
                    throw new IOException("Original image changed");
                try(InputStream image=new FileInputStream(source)){
                    long left=page.size;byte[] buf=new byte[32768];
                    while(left>0){
                        guard.check();
                        int n=image.read(buf,0,(int)Math.min(left,buf.length));
                        if(n<=0)throw new EOFException();
                        out.write(buf,0,n);left-=n;
                    }
                }
                if(source.length()!=page.size||source.lastModified()!=page.mtime)throw new IOException("Original image changed");
            }
            // Live permits also cover network wait. Closing the socket on
            // recording/power/identity change cancels the current HTTP call.
            guard.check();out.write(1);out.flush();
            for(;;){
                code=in.read();
                if(code==0){guard.check();out.write(1);out.flush();continue;}
                if(code!=1)throw new IOException("Image transfer interrupted");
                JSONObject reply=readReply(in);guard.check();
                if(!reply.optBoolean("ok"))throw new IOException("Image operation failed: "+reply.optString("error"));
                if(!reply.optString("binding").matches("[a-f0-9]{64}")||
                   !request.getString("document_id").equals(reply.getJSONObject("result").optString("document_id"))||
                   (request.has("binding")&&!request.getString("binding").equals(reply.optString("binding"))))
                    throw new IOException("Image response identity changed");
                return reply;
            }
        }
    }
}
