package org.sogoupromise.asrpoc;

import android.app.Activity;
import android.content.Context;
import android.os.*;
import android.util.AtomicFile;
import org.json.*;
import java.io.*;
import java.lang.reflect.*;
import java.util.*;

/** Event-driven reconciliation of saved shorthand sessions. No periodic idle scan. */
final class AutoDispatch {
    interface Start {boolean run();}
    interface Guard {void check() throws Exception;}
    private static final Handler MAIN=new Handler(Looper.getMainLooper());
    private static Object live,observer;
    private static volatile boolean attached;
    private static volatile int transitions;
    private static int previous=-1,retries;
    private static boolean requested;
    private static Start start;
    private static final Runnable TRIGGER=new Runnable(){public void run(){
        if(!requested||start==null)return;
        if(start.run()){requested=false;return;}
        if(++retries<=12)MAIN.postDelayed(this,5000);
    }};
    static void attach(Activity a,Start work){
        start=work;
        if(!"com.sogou.iot.dolphin.launcher".equals(a.getPackageName()))return;
        NativeAudioCompanion.trigger();
        try{
            Object repo=a.getClass().getMethod("getRecord").invoke(a);
            Object next=repo.getClass().getMethod("getRecordStatus").invoke(repo);
            ClassLoader cl=repo.getClass().getClassLoader();
            Class<?> obs=Class.forName("androidx.lifecycle.Observer",false,cl);
            Class<?> ld=Class.forName("androidx.lifecycle.LiveData",false,cl);
            if(next!=live){
                if(live!=null&&observer!=null)ld.getMethod("removeObserver",obs).invoke(live,observer);
                live=null;observer=null;attached=false;
                Object proxy=Proxy.newProxyInstance(cl,new Class<?>[]{obs},(p,m,args)->{
                    if("hashCode".equals(m.getName()))return System.identityHashCode(p);
                    if("equals".equals(m.getName()))return p==args[0];
                    if("toString".equals(m.getName()))return "SogouPromiseSavedObserver";
                    if("onChanged".equals(m.getName())&&args!=null&&args.length==1&&args[0] instanceof Integer){
                        int value=(Integer)args[0];
                        LiveCaption.recordState(value);
                        if(value==2&&(previous==1||previous==3)){transitions++;NativeAudioCompanion.trigger();}
                        if(value==2)schedule(6000);
                        previous=value;
                    }
                    return null;
                });
                ld.getMethod("observeForever",obs).invoke(next,proxy);
                live=next;observer=proxy;attached=true;
            }
        }catch(Throwable e){android.util.Log.w("SogouASRProbe","Saved observer unavailable: "+e.getClass().getSimpleName());}
        schedule(6000);
    }
    static void schedule(long delay){
        if(Looper.myLooper()!=Looper.getMainLooper()){MAIN.post(()->schedule(delay));return;}
        requested=true;retries=0;MAIN.removeCallbacks(TRIGGER);MAIN.postDelayed(TRIGGER,delay);
    }
    static void idle(){
        MAIN.post(()->{if(requested){MAIN.removeCallbacks(TRIGGER);MAIN.postDelayed(TRIGGER,2000);}});
    }
    private static final Runnable CLOUD_RETRY=()->schedule(0);
    static void cloudRetry(boolean pending){
        MAIN.post(()->{MAIN.removeCallbacks(CLOUD_RETRY);if(pending)MAIN.postDelayed(CLOUD_RETRY,30000);});
    }
    static void retry(){
        // Only bounded retries for transient state/IPC failure; later save/resume
        // or power recovery also triggers reconciliation.
        MAIN.post(()->{if(++retries<=12){requested=true;MAIN.removeCallbacks(TRIGGER);MAIN.postDelayed(TRIGGER,5000);}});
    }
    static File privateDir(Context c){return new File(c.getFilesDir(),"sogoupromise-asr-poc");}
    static void report(Context c,String status,int count)throws Exception{
        write(new File(privateDir(c),"auto-v17-report.json"),new JSONObject().put("status",status)
            .put("observer_attached",attached).put("save_transitions",transitions).put("candidate_count",count)
            .put("pid",android.os.Process.myPid()));
    }
    private static void write(File path,JSONObject data)throws Exception{
        AtomicFile f=new AtomicFile(path);FileOutputStream out=f.startWrite();
        try{out.write(data.toString().getBytes("UTF-8"));out.getFD().sync();f.finishWrite(out);}
        catch(Exception e){f.failWrite(out);throw e;}
    }
    static List<HistoryImport.Entry> candidates(Context c,Guard guard)throws Exception{
        File dir=privateDir(c),base=new File(dir,"auto-v17-baseline.json");
        if(!new File(dir,"auto-v17-enabled").isFile())return Collections.emptyList();
        guard.check();
        if(!base.exists()&&!new File(base.getPath()+".bak").exists()){
            Set<String> ids=HistoryImport.allSessionIds(c);
            Thread.sleep(2000);guard.check();
            if(!ids.equals(HistoryImport.allSessionIds(c)))throw new IOException("Catalog changing during baseline");
            write(base,new JSONObject().put("schema",1).put("ids",new JSONArray(ids)));
            report(c,"baseline_ready",ids.size());return Collections.emptyList();
        }
        JSONObject snapshot=HistoryImport.readJson(base);
        if(snapshot==null||snapshot.getInt("schema")!=1)throw new IOException("Invalid baseline");
        JSONArray ids=snapshot.getJSONArray("ids");Set<String> old=new HashSet<>();
        for(int i=0;i<ids.length();i++)old.add(ids.getString(i));
        Map<String,HistoryImport.Entry> first=new HashMap<>();
        for(HistoryImport.Entry e:HistoryImport.catalogAuto(c))
            if(!old.contains(e.id)&&eligible(e))first.put(e.id,e);
        if(first.isEmpty()){report(c,"idle",0);return Collections.emptyList();}
        Thread.sleep(2000);guard.check();
        List<HistoryImport.Entry> result=new ArrayList<>();
        for(HistoryImport.Entry e:HistoryImport.catalogAuto(c))
            if(eligible(e)&&HistoryImport.same(e,first.get(e.id)))result.add(e);
        report(c,"stable_candidates",result.size());
        return result;
    }
    private static boolean eligible(HistoryImport.Entry e){
        return e.id.matches("[0-9]{1,20}")&&e.duration>0&&e.size>44&&
            (e.language==null||e.language.isEmpty()||e.language.toLowerCase(Locale.ROOT).startsWith("zh"));
    }
    static JSONObject find(JSONObject state,HistoryImport.Entry e)throws Exception{
        JSONArray rows=state.optJSONArray("recordings");
        if(rows==null)return null;
        String fp=HistoryImport.identity(e);
        for(int i=0;i<rows.length();i++){
            JSONObject x=rows.getJSONObject(i);
            if(e.id.equals(x.optString("id"))){
                if(!fp.equals(x.optString("fingerprint")))throw new IOException("Recording identity changed");
                return x;
            }
        }
        return null;
    }
    static JSONObject offer(HistoryImport.Entry e)throws Exception{
        JSONObject r=AgentProbe.request(new JSONObject().put("op","record_offer").put("id",e.id)
            .put("fingerprint",HistoryImport.identity(e)));
        JSONObject x=find(r,e);if(x==null)throw new IOException("No durable offer receipt");NativeListStatus.changed();return x;
    }
    static void result(HistoryImport.Entry e,String result)throws Exception{
        JSONObject r=AgentProbe.request(new JSONObject().put("op","record_result").put("id",e.id)
            .put("fingerprint",HistoryImport.identity(e)).put("result",result));
        JSONObject x=find(r,e);if(x==null||!result.equals(x.optString("state")))throw new IOException("No durable result receipt");
        NativeListStatus.changed();
    }
}
