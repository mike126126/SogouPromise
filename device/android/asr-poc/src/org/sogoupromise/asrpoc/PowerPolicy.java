package org.sogoupromise.asrpoc;

import android.content.*;
import android.os.*;
import java.io.IOException;

/** Process-local policy. Reads sticky system battery state; never changes system settings. */
final class PowerPolicy {
    static final String TAG="SogouPromise:OfflineASR";
    private static volatile State state;
    private static boolean low, hot;
    private static boolean registered;
    private static final class State {
        final int percent, temperature, plugged;
        final String reason;
        State(int p,int t,int plug,String why){percent=p;temperature=t;plugged=plug;reason=why;}
    }
    static synchronized void install(Context context,Runnable onAllowed) {
        if(registered)return;
        IntentFilter filter=new IntentFilter(Intent.ACTION_BATTERY_CHANGED);
        BroadcastReceiver receiver=new BroadcastReceiver(){
            @Override public void onReceive(Context c,Intent i){
                State old=state;
                update(i);
                State now=state;
                if(now!=null&&now.reason.isEmpty()&&(old==null||!old.reason.isEmpty()))onAllowed.run();
            }
        };
        Intent initial=context.registerReceiver(receiver,filter);
        registered=true;
        update(initial);
    }
    private static synchronized void update(Intent i){
        if(i==null){state=new State(-1,-1,0,"battery_unknown");return;}
        int level=i.getIntExtra(BatteryManager.EXTRA_LEVEL,-1);
        int scale=i.getIntExtra(BatteryManager.EXTRA_SCALE,-1);
        int plug=i.getIntExtra(BatteryManager.EXTRA_PLUGGED,-1);
        int temp=i.getIntExtra(BatteryManager.EXTRA_TEMPERATURE,Integer.MIN_VALUE);
        if(level<0||scale<=0||level>scale||plug<0||temp==Integer.MIN_VALUE||temp< -200||temp>1000){
            state=new State(-1,-1,0,"battery_unknown");return;
        }
        int percent=(int)(100L*level/scale);
        if(plug!=0)low=false;
        else if(percent<=20)low=true;
        else if(percent>=25)low=false;
        if(temp>=450)hot=true;else if(temp<=420)hot=false;
        String reason=hot?"battery_hot":percent<=5?"battery_critical":low?"battery_low":"";
        state=new State(percent,temp,plug,reason);
    }
    static boolean allowed(){State s=state;return s!=null&&s.reason.isEmpty();}
    static final class Blocked extends IOException {
        Blocked(String message){super(message);}
    }
    static final class Unavailable extends IOException {
        Unavailable(String message,Throwable cause){super(message,cause);}
    }
    static final class Lease {
        final Context context;
        PowerManager.WakeLock lock;
        long renewAt;
        int acquisitions;
        final org.json.JSONArray samples=new org.json.JSONArray();
        long sampleAt;
        String lastSignal="not_checked";
        Lease(Context c){context=c;}
        void check()throws IOException{
            State s=state;
            if(s==null){lastSignal="battery_unknown";throw new Blocked(lastSignal);}
            lastSignal=s.reason.isEmpty()?"allowed":s.reason;
            if(!s.reason.isEmpty())throw new Blocked(s.reason+" percent="+s.percent+" temperature_deci_c="+s.temperature+" plugged="+s.plugged);
            long now=SystemClock.elapsedRealtime();
            if(now>=sampleAt){
                sampleAt=now+15000L;
                try{
                    PowerManager pm=(PowerManager)context.getSystemService(Context.POWER_SERVICE);
                    samples.put(new org.json.JSONObject().put("elapsed_ms",now).put("percent",s.percent)
                        .put("plugged",s.plugged).put("temperature_deci_c",s.temperature)
                        .put("interactive",pm!=null&&pm.isInteractive()));
                }catch(Exception ignored){}
            }
            if(lock!=null&&now<renewAt&&lock.isHeld())return;
            try{
                if(lock==null){
                    PowerManager pm=(PowerManager)context.getSystemService(Context.POWER_SERVICE);
                    if(pm==null)throw new IllegalStateException("No power manager");
                    lock=pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,TAG);
                    lock.setReferenceCounted(false);
                }
                // Renewable lease, not an unbounded wake lock. Native stalls stop renewals.
                lock.acquire(120000L);
                if(!lock.isHeld())throw new IllegalStateException("Wake lock not held");
                renewAt=now+30000L;acquisitions++;
            }catch(RuntimeException e){lastSignal="wake_lock_unavailable";throw new Unavailable(lastSignal,e);}
        }
        boolean release(){
            try{if(lock!=null&&lock.isHeld())lock.release();return lock==null||!lock.isHeld();}
            catch(RuntimeException e){return false;}
        }
    }
}
