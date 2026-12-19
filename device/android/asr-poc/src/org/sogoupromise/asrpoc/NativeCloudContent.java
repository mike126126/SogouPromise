package org.sogoupromise.asrpoc;

import android.net.LocalSocket;
import android.net.LocalSocketAddress;
import android.os.Looper;
import org.json.JSONObject;
import java.io.*;

/** Calls the unprivileged Agent; no device credential ever enters OEM UI. */
final class NativeCloudContent {
    static JSONObject request(String op,HistoryImport.Entry entry,String template,long generation)throws Exception{
        if(Looper.myLooper()==Looper.getMainLooper())throw new IOException("Network request on main thread");
        OemRecordingState state=new OemRecordingState();
        if(!state.read().idle())throw new IOException("Recording has priority");
        JSONObject input=new JSONObject().put("op",op);
        if(entry!=null)input.put("record_id",CloudSpool.recordId(entry));
        if(template!=null&&!template.isEmpty())input.put("template",template);
        if(generation>0)input.put("expected_generation",generation);
        try(LocalSocket socket=new LocalSocket()){
            socket.connect(new LocalSocketAddress("org.sogoupromise.agent.content.v1",LocalSocketAddress.Namespace.ABSTRACT));
            socket.setSoTimeout(10000);
            if(socket.getPeerCredentials().getUid()!=65534)throw new IOException("Unexpected content agent");
            socket.getOutputStream().write((input.toString()+"\n").getBytes("UTF-8"));
            socket.getOutputStream().flush();
            int max="list".equals(op)||"templates".equals(op)?96*1024:8*1024*1024+1024;
            ByteArrayOutputStream out=new ByteArrayOutputStream();byte[] b=new byte[8192];int n;
            InputStream in=socket.getInputStream();
            while((n=in.read(b))!=-1){
                if(out.size()+n>max)throw new IOException("Content response too large");
                out.write(b,0,n);
            }
            JSONObject reply=new JSONObject(out.toString("UTF-8"));
            if(!reply.optBoolean("ok")||!state.read().idle())throw new IOException("Content temporarily unavailable");
            JSONObject result=reply.getJSONObject("content");
            if(entry!=null&&!CloudSpool.recordId(entry).equals(result.optString("record_id")))throw new IOException("Content identity mismatch");
            return result;
        }
    }
}
