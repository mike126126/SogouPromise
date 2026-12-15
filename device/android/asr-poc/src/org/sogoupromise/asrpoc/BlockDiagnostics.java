package org.sogoupromise.asrpoc;

import android.content.Context;
import android.os.Looper;
import android.os.SystemClock;
import de.robv.android.xposed.*;
import org.json.*;
import java.io.*;
import java.lang.reflect.Method;
import java.util.concurrent.atomic.AtomicBoolean;

/** Passive OEM watchdog event capture, no polling, no alteration of warning or restart. */
final class BlockDiagnostics {
    private static volatile File directory;
    private static volatile long lastCapture=-60000;
    private static final AtomicBoolean writing=new AtomicBoolean();
    static void attach(Context c){directory=new File(c.getFilesDir(),"sogoupromise-asr-poc");}
    static void install(ClassLoader cl)throws Exception{
        Class<?> monitor=Class.forName("com.sogou.iot.arch.anr.TrBlockMonitor",false,cl);
        Class<?> block=Class.forName("com.sogou.iot.arch.anr.BlockInfo",false,cl);
        Method duration=block.getMethod("getBlockTime"),type=block.getMethod("getType"),watcher=block.getMethod("getWatcherType");
        Method event=monitor.getDeclaredMethod("anrHapped",block);
        XposedBridge.hookMethod(event,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                File dir=directory;long now=SystemClock.elapsedRealtime();
                if(dir==null||now-lastCapture<10000||!writing.compareAndSet(false,true))return;
                lastCapture=now;
                try{
                    Object b=p.args[0];if(b==null){writing.set(false);return;}
                    long elapsed=((Number)duration.invoke(b)).longValue();
                    String kind=String.valueOf(type.invoke(b)),source=String.valueOf(watcher.invoke(b));
                    // Capture at the OEM event, before its own UI reminder. This
                    // sample may already reflect recovery, so do not infer a cause.
                    Thread main=Looper.getMainLooper().getThread();
                    StackTraceElement[] trace=main.getStackTrace();
                    long wall=System.currentTimeMillis();
                    Thread t=new Thread(()->{
                        try{
                            JSONObject report=new JSONObject().put("pid",android.os.Process.myPid()).put("wall_ms",wall)
                                .put("elapsed_ms",now).put("oem_block_time",elapsed).put("type",kind).put("watcher",source);
                            JSONArray frames=new JSONArray();
                            for(int i=0;i<Math.min(80,trace.length);i++)frames.put(trace[i].toString());
                            report.put("main_stack_at_event",frames);
                            // Eight bounded slots; no recordings, transcript, URLs or credentials.
                            File slot=new File(dir,"block-v183-"+(wall/10000%8)+".json");
                            android.util.AtomicFile f=new android.util.AtomicFile(slot);FileOutputStream out=f.startWrite();
                            try{out.write(report.toString().getBytes("UTF-8"));f.finishWrite(out);}
                            catch(Exception e){f.failWrite(out);}
                        }catch(Throwable ignored){}finally{writing.set(false);}
                    },"SogouBlockEvidence");t.setPriority(Thread.MIN_PRIORITY);t.start();
                }catch(Throwable ignored){writing.set(false);}
            }
        });
    }
}
