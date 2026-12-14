package org.sogoupromise.asrpoc;

import android.app.Activity;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import org.json.JSONObject;
import java.io.*;
import java.lang.reflect.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicBoolean;

/** Explicit, bounded diagnostic. No ASR, mic open, OEM DB or state mutations. */
final class StateProbe {
    private static final AtomicBoolean RUNNING=new AtomicBoolean();
    static boolean startIfRequested(Activity activity,File dir){
        File flag=new File(dir,"test-oem-state");
        if(!flag.exists())return false;
        if(!RUNNING.compareAndSet(false,true))return true;
        try{
            Object repo=activity.getClass().getMethod("getRecord").invoke(activity);
            if(repo==null)throw new IOException("Missing RecordRepository");
            Method current=repo.getClass().getMethod("getCurrentState");
            Method status=repo.getClass().getMethod("getRecordStatus");
            Method engine=repo.getClass().getMethod("getEngineState");
            Method session=repo.getClass().getMethod("getRecordSession");
            Field pause=repo.getClass().getDeclaredField("isPause");
            pause.setAccessible(true);
            Method liveValue=Class.forName("androidx.lifecycle.LiveData",false,repo.getClass().getClassLoader()).getMethod("getValue");
            Handler handler=new Handler(Looper.getMainLooper());
            Thread worker=new Thread(()->{
                long deadline=SystemClock.elapsedRealtime()+10*60*1000L;
                try(FileOutputStream out=new FileOutputStream(new File(dir,"oem-state.jsonl"),true)){
                    while(flag.exists()&&SystemClock.elapsedRealtime()<deadline){
                        FutureTask<JSONObject> task=new FutureTask<>(()->{
                            JSONObject j=new JSONObject().put("elapsed_ms",SystemClock.elapsedRealtime())
                                .put("pid",android.os.Process.myPid())
                                .put("current_state",scalar(current.invoke(repo)))
                                .put("record_status",scalar(liveValue.invoke(status.invoke(repo))))
                                .put("engine_state",scalar(liveValue.invoke(engine.invoke(repo))))
                                .put("is_pause",pause.getBoolean(repo))
                                .put("session_present",session.invoke(repo)!=null);
                            return j;
                        });
                        if(!handler.post(task))throw new IOException("Main thread unavailable");
                        JSONObject row;
                        try{row=task.get(2,TimeUnit.SECONDS);}
                        catch(Exception e){task.cancel(false);row=new JSONObject().put("error",e.toString());}
                        try(BufferedReader r=new BufferedReader(new FileReader("/proc/asound/card1/pcm1c/sub0/status"))){
                            row.put("pcm",r.readLine());
                        }catch(Exception e){row.put("pcm_error",e.toString());}
                        out.write((row.toString()+"\n").getBytes("UTF-8"));
                        out.flush();
                        Thread.sleep(1000);
                    }
                }catch(Throwable e){writeError(dir,e);}
                finally{RUNNING.set(false);}
            },"SogouOEMStateProbe");
            worker.setPriority(Thread.MIN_PRIORITY);
            worker.start();
        }catch(Throwable e){RUNNING.set(false);writeError(dir,e);}
        return true;
    }
    private static Object scalar(Object v){
        if(v==null)return JSONObject.NULL;
        if(v instanceof Number||v instanceof Boolean)return v;
        if(v instanceof Enum)return ((Enum<?>)v).name();
        // Do not serialize arbitrary OEM objects or user content.
        return "type:"+v.getClass().getName();
    }
    private static void writeError(File dir,Throwable e){
        try(FileOutputStream out=new FileOutputStream(new File(dir,"oem-state.jsonl"),true)){
            out.write((new JSONObject().put("error",e.toString()).toString()+"\n").getBytes("UTF-8"));
        }catch(Exception ignored){}
    }
}
