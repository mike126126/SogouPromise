package org.sogoupromise.asrpoc;

import android.content.Context;
import android.net.LocalSocket;
import android.net.LocalSocketAddress;
import android.util.AtomicFile;
import org.json.JSONObject;
import java.io.*;
import java.util.concurrent.atomic.AtomicBoolean;

/** Bounded, UID-checked requests; never called on the UI thread. */
final class AgentProbe {
    private static final AtomicBoolean STARTED=new AtomicBoolean();
    static JSONObject request(JSONObject request)throws Exception{
        try(LocalSocket socket=new LocalSocket()){
            socket.connect(new LocalSocketAddress("org.sogoupromise.agent.v16",LocalSocketAddress.Namespace.ABSTRACT));
            socket.setSoTimeout(3000);
            if(socket.getPeerCredentials().getUid()!=65534)throw new IOException("Unexpected agent UID");
            socket.getOutputStream().write((request.toString()+"\n").getBytes("UTF-8"));
            socket.getOutputStream().flush();
            ByteArrayOutputStream out=new ByteArrayOutputStream();byte[] b=new byte[4096];int n;
            InputStream in=socket.getInputStream();
            while((n=in.read(b))!=-1){if(out.size()+n>65536)throw new IOException("Response too large");out.write(b,0,n);}
            JSONObject result=new JSONObject(out.toString("UTF-8"));
            if(!result.optBoolean("ok")||!"0.19.2-poc".equals(result.optString("version"))||result.optInt("uid")!=65534)
                throw new IOException("Agent request rejected: "+result.optString("error","protocol mismatch"));
            return result;
        }
    }
    static void start(Context app){
        if(!"com.sogou.iot.dolphin.launcher".equals(app.getPackageName())||!STARTED.compareAndSet(false,true))return;
        Thread worker=new Thread(()->{
            for(int i=0;i<8;i++){
                try{
                    JSONObject result=request(new JSONObject().put("op","status"));
                    JSONObject marker=new JSONObject().put("status","ok").put("oem_pid",android.os.Process.myPid())
                        .put("oem_uid",android.os.Process.myUid()).put("agent_pid",result.getInt("pid"))
                        .put("agent_uid",result.getInt("uid")).put("protocol",result.getString("version"));
                    File dir=new File(app.getFilesDir(),"sogoupromise-asr-poc");
                    AtomicFile f=new AtomicFile(new File(dir,"agent-v192-handshake.json"));
                    FileOutputStream stream=f.startWrite();
                    try{stream.write(marker.toString().getBytes("UTF-8"));f.finishWrite(stream);}
                    catch(Exception e){f.failWrite(stream);throw e;}
                    return;
                }catch(Exception e){
                    android.util.Log.w("SogouASRProbe","Agent handshake failed: "+e.getClass().getSimpleName());
                    try{Thread.sleep(1000);}catch(InterruptedException interrupted){return;}
                }
            }
            STARTED.set(false);
        },"SogouAgentHandshake");
        worker.setPriority(Thread.MIN_PRIORITY);worker.start();
    }
}
