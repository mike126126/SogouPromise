package org.sogoupromise.asrpoc;

import android.app.Activity;
import android.os.Handler;
import android.os.Looper;
import java.io.IOException;
import java.lang.ref.WeakReference;
import java.lang.reflect.*;
import java.util.concurrent.*;

/** E2 OEM state mapping verified on-device in v0.9. Read on the main looper,
 * with one bounded request at a time; never mutate the recording repository. */
final class OemRecordingState {
    private static volatile WeakReference<Activity> launcher=new WeakReference<>(null);
    private final Handler main=new Handler(Looper.getMainLooper());
    // Reflection handles are cached on the main thread only, never the state.
    private Class<?> type;
    private Method current,status,session,liveValue;
    private Field pause;
    static void attach(Activity activity){launcher=new WeakReference<>(activity);}
    static final class Snapshot {
        final int current,status;
        final boolean paused,session;
        Snapshot(int c,int s,boolean p,boolean r){current=c;status=s;paused=p;session=r;}
        boolean idle(){return current==2&&status==2&&!paused&&!session;}
        String signal(){return "oem current="+current+" status="+status+" pause="+paused+" session="+session;}
    }
    Snapshot read()throws IOException{
        FutureTask<Snapshot> task=new FutureTask<>(()->readOnMain());
        if(Looper.myLooper()==Looper.getMainLooper())task.run();
        else if(!main.post(task))throw new IOException("OEM main looper unavailable");
        try{return task.get(1000,TimeUnit.MILLISECONDS);}
        catch(Exception e){task.cancel(false);main.removeCallbacks(task);throw new IOException("OEM state unavailable",e);}
    }
    private Snapshot readOnMain()throws Exception{
        Activity a=launcher.get();
        if(a==null||a.isDestroyed()||a.isFinishing())throw new IOException("OEM launcher unavailable");
        if(!"com.sogou.iot.dolphin.launcher".equals(a.getPackageName()))throw new IOException("OEM state mapping not validated for this model");
        Object repo=a.getClass().getMethod("getRecord").invoke(a);
        if(repo==null)throw new IOException("Missing RecordRepository");
        if(type!=repo.getClass()){
            Class<?> c=repo.getClass();
            current=c.getMethod("getCurrentState");
            status=c.getMethod("getRecordStatus");
            session=c.getMethod("getRecordSession");
            pause=c.getDeclaredField("isPause");pause.setAccessible(true);
            liveValue=Class.forName("androidx.lifecycle.LiveData",false,c.getClassLoader()).getMethod("getValue");
            type=c;
        }
        Object c=current.invoke(repo),s=liveValue.invoke(status.invoke(repo));
        if(!(c instanceof Integer)||!(s instanceof Integer))throw new IOException("Unexpected OEM state type");
        return new Snapshot((Integer)c,(Integer)s,pause.getBoolean(repo),session.invoke(repo)!=null);
    }
}
