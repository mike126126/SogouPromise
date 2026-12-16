package org.sogoupromise.asrpoc;

import android.app.Activity;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.util.Log;
import android.view.View;
import de.robv.android.xposed.XC_MethodHook;
import de.robv.android.xposed.XposedBridge;
import java.io.File;
import java.lang.ref.WeakReference;
import java.lang.reflect.*;
import java.util.Locale;
import java.util.Map;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import org.json.*;

/**
 * E2 experimental live caption fallback. Observes existing PCM, never opens
 * a microphone, writes a recording, changes the OEM engine/network state, or
 * stores a transcript. Saved-file ASR remains the authoritative transcript.
 */
final class LiveCaption {
    private static final String TAG="SogouLiveASR";
    private static final String BASE="com.sogou.iot.voice.front.";
    private static final String MODEL="/vendor/etc/sogou/model/zh/model/butterfly/model_CH.awb";
    private static final int MAX_QUEUED=64000,MAX_BLOCK=32000;
    private static final Handler MAIN=new Handler(Looper.getMainLooper());
    private static final ThreadLocal<Object> TASK=new ThreadLocal<>();
    private static final ThreadLocal<Boolean> RENDERING=new ThreadLocal<>();
    private static volatile boolean installed;
    private static volatile Session session;
    private static final Object ROUTE_LOCK=new Object();
    private static String observedSource="";
    private static volatile WeakReference<Activity> activity=new WeakReference<>(null);
    private static WeakReference<Object> fragment=new WeakReference<>(null);
    private static ClassLoader loader;
    private static Class<?> sessionType;
    private static Method refresh,sentenceString,getView;
    private static Constructor<?> sentenceCtor;
    private static Field taskSession,changeSession,language,engine,inputTotal;
    private static int recordState=2;
    private static boolean warned;
    private static boolean pausedEligible;
    private static final LiveCaptionStatusView STATUS=new LiveCaptionStatusView();
    private static final Runnable POLL=new Runnable(){public void run(){
        if(!installed||recordState!=1)return;
        updateSession();
        updateStatus();
        MAIN.postDelayed(this,250);
    }};

    static void attach(Activity a){activity=new WeakReference<>(a);}
    static void recordState(int value){
        if(!installed)return;
        try{
            if(Looper.myLooper()!=Looper.getMainLooper()){MAIN.post(()->recordState(value));return;}
            if(value==3&&session!=null)pausedEligible=true;
            else if(value!=3)pausedEligible=false;
            recordState=value;MAIN.removeCallbacks(POLL);
            if(value==1){updateSession();MAIN.postDelayed(POLL,250);}
            else endSession();
            updateStatus();
        }catch(Throwable e){Log.w(TAG,"STATE_ERROR "+e.getClass().getSimpleName());}
    }
    private static Field field(Class<?> c,String n)throws Exception{
        Field f=c.getDeclaredField(n);f.setAccessible(true);return f;
    }
    static void install(ClassLoader cl)throws Exception{
        if(installed)return;
        loader=cl;
        Class<?> f=Class.forName("com.sogou.iot.b1pro.launcher.ui.main.MainFragment",false,cl);
        Class<?> sentence=Class.forName(BASE+"Sentence",false,cl);
        Class<?> task=Class.forName(BASE+"LongEngineTask",false,cl);
        Class<?> manager=Class.forName("com.sogou.speech.longasr.main.imple.DictationProcessManager",false,cl);
        Class<?> data=Class.forName("com.sogou.iot.voice.data.AngleByteArrayData",false,cl);
        Class<?> fun=Class.forName("kotlin.jvm.functions.Function1",false,cl);
        sessionType=Class.forName("com.sogou.iot.b1pro.launcher.db.Session",false,cl);
        refresh=f.getDeclaredMethod("refreshTextView",sentence,long.class);refresh.setAccessible(true);
        sentenceCtor=sentence.getDeclaredConstructor(String.class,String.class,long.class,long.class,boolean.class);
        sentenceCtor.setAccessible(true);sentenceString=sentence.getMethod("getString");
        getView=f.getMethod("getView");
        taskSession=field(task,"sessionId");changeSession=field(task,"changeSessionId");
        language=field(task,"fromLanguage");engine=field(task,"engine");inputTotal=field(task,"inputTotalNum");
        Method execute=task.getDeclaredMethod("execute",data,fun);
        Method switchLanguage=task.getDeclaredMethod("switchLanguage",String.class,String.class);
        Method feed=manager.getDeclaredMethod("feedExtAudio",int.class,Object.class,Map.class);
        Method layout=f.getDeclaredMethod("showContentLay");
        if(feed.getReturnType()!=int.class||execute.getReturnType()!=void.class||refresh.getReturnType()!=void.class)
            throw new IllegalStateException("OEM signatures");
        // All callbacks remain inert until every hook has been registered.
        XposedBridge.hookMethod(execute,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){if(installed)TASK.set(p.thisObject);}
            @Override protected void afterHookedMethod(MethodHookParam p){TASK.remove();}
        });
        // Observe successful OEM language transitions, including those without
        // PCM callbacks. This is observational: never replace the OEM method.
        XposedBridge.hookMethod(switchLanguage,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                if(!installed||p.hasThrowable())return;
                try{
                    synchronized(ROUTE_LOCK){
                        Session s=session;
                        if(s!=null&&matchesTask(p.thisObject,s))
                            selectRoute(s,LiveLanguage.normalize(language.get(p.thisObject)));
                    }
                }catch(Throwable e){Log.w(TAG,"LIVE_LANGUAGE_OBSERVE_ERROR "+e.getClass().getSimpleName());}
            }
        });
        XposedBridge.hookMethod(feed,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                if(!installed)return;
                try{tap(p.thisObject,p.args);}catch(Throwable e){Session s=session;if(s!=null)s.fail("tap_"+e.getClass().getSimpleName());}
            }
        });
        XposedBridge.hookMethod(layout,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                if(!installed||Looper.myLooper()!=Looper.getMainLooper())return;
                fragment=new WeakReference<>(p.thisObject);
                Session s=session;if(s!=null&&s.shown&&!s.oem&&!s.failed)showList(p.thisObject);
                updateStatus();
            }
        });
        XposedBridge.hookMethod(refresh,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                if(!installed||Boolean.TRUE.equals(RENDERING.get()))return;
                try{
                    Session s=session;
                    if(s!=null&&p.args[0]!=null){
                        Object text=sentenceString.invoke(p.args[0]);
                        if(text instanceof String&&!((String)text).trim().isEmpty()){
                            // Never compete with a functioning native result producer.
                            s.oem=true;Log.i(TAG,"OEM_CAPTION_PRESENT");
                        }
                    }
                }catch(Throwable ignored){}
            }
        });
        installed=true;Log.i(TAG,"LIVE_HOOKS_INSTALLED=1");
    }
    private static void closeSession(Session s){
        if(s!=null){s.closed=true;Log.i(TAG,"LIVE_SESSION_END frames="+s.frames.get()+" displayed="+s.displayed.get());}
    }
    private static void endSession(){
        synchronized(ROUTE_LOCK){
            Session s=session;session=null;observedSource="";closeSession(s);
        }
    }
    private static boolean matchesTask(Object t,Session s)throws Exception{
        return taskSession.getLong(t)==s.id||changeSession.getLong(t)==s.id;
    }
    // A language generation owns its own failure flag, worker, and callbacks.
    // Old workers keep the exclusive Probe lease until native cleanup completes.
    // Never join a native worker on the audio or UI thread.
    private static Session selectRoute(Session s,String route){
        if(session!=s)return session;
        if(s.route.equals(route))return s;
        closeSession(s);
        Session next=new Session(s.id,route);
        session=next;
        Log.i(TAG,"LIVE_LANGUAGE_CHANGED supported="+LiveLanguage.mandarin(route));
        return next;
    }
    private static void updateSession(){
        try{
            Activity a=activity.get();
            if(a==null||a.isDestroyed()||a.isFinishing()){endSession();return;}
            Object repo=a.getClass().getMethod("getRecord").invoke(a);
            Object raw=repo.getClass().getMethod("getRecordSession").invoke(repo);
            if(raw==null){endSession();return;}
            if(!sessionType.isInstance(raw)){
                if(!warned){warned=true;Log.i(TAG,"SESSION_TYPE_UNSUPPORTED "+raw.getClass().getSimpleName());}
                endSession();return;
            }
            Object mode=sessionType.getMethod("getSessionType").invoke(raw);
            Object lang=sessionType.getMethod("getSourceLanguage").invoke(raw);
            Object id=sessionType.getMethod("getSessionId").invoke(raw);
            String l=LiveLanguage.normalize(lang);
            if(!"Shorthand".equals(String.valueOf(mode))||!(id instanceof Number)||((Number)id).longValue()<=0){
                endSession();return;
            }
            long sid=((Number)id).longValue();
            synchronized(ROUTE_LOCK){
                Session s=session;
                if(s==null||s.id!=sid){
                    closeSession(s);observedSource=l;session=new Session(sid,l);
                    Log.i(TAG,"LIVE_SESSION_READY=1");
                }else if(!l.equals(observedSource)){
                    // React to a changed session selection, but do not reset the
                    // task-observed route on every poll of a stale session field.
                    observedSource=l;selectRoute(s,l);
                }
            }
        }catch(Throwable e){endSession();if(!warned){warned=true;Log.w(TAG,"SESSION_READ_ERROR "+e.getClass().getSimpleName());}}
    }
    private static final class Session {
        final long id;
        final String route;
        volatile boolean closed,failed,oem,shown,engineStarted,engineReleased;
        volatile Worker worker;
        final AtomicInteger frames=new AtomicInteger(),displayed=new AtomicInteger();
        Session(long id,String route){this.id=id;this.route=route;}
        boolean active(){return session==this&&!closed&&!failed&&!oem&&LiveLanguage.mandarin(route)&&PowerPolicy.allowed();}
        void fail(String why){if(!failed){failed=true;Log.w(TAG,"LIVE_DEFERRED "+why);}}
    }
    private static void tap(Object manager,Object[] args)throws Exception{
        Object t=TASK.get();
        if(t==null||args==null||args.length!=3||!(args[0] instanceof Integer)||((Integer)args[0])<=0||!(args[1] instanceof short[]))return;
        short[] pcm=(short[])args[1];
        if(pcm.length==0)return;
        Session s;Worker w;
        synchronized(ROUTE_LOCK){
            s=session;
            if(s==null||engine.get(t)!=manager||!matchesTask(t,s))return;
            // Route selection must precede active(): a failed previous generation
            // must not prevent returning from an unsupported language.
            s=selectRoute(s,LiveLanguage.normalize(language.get(t)));
            if(s==null||!s.active())return;
            if(pcm.length>MAX_BLOCK){s.fail("pcm_block_limit");return;}
            w=s.worker;
            if(w==null){
                if(!Probe.acquireLiveEngine())return;
                try{
                    long off=Math.max(0,inputTotal.getLong(t)/2L);
                    w=new Worker(s,off);s.worker=w;w.start();
                }catch(Throwable e){Probe.releaseLiveEngine(true);s.fail("worker_start");return;}
            }
        }
        if(w.offer(pcm))s.frames.incrementAndGet();
    }
    private static final class Worker extends Thread {
        final Session s;
        final ArrayBlockingQueue<short[]> queue=new ArrayBlockingQueue<>(8);
        final AtomicInteger queued=new AtomicInteger();
        volatile long endSample;
        long begin,lastPartialAt,lastFinalEnd=-1;
        String lastFinal="";
        Worker(Session s,long off){super("SogouLiveASR");this.s=s;begin=off;endSample=off;setPriority(Thread.MIN_PRIORITY);}
        boolean offer(short[] pcm){
            if(!s.active())return false;
            int n=pcm.length;
            if(queued.addAndGet(n)>MAX_QUEUED){queued.addAndGet(-n);s.fail("pcm_backpressure");return false;}
            if(!queue.offer(pcm.clone())){queued.addAndGet(-n);s.fail("pcm_queue_full");return false;}
            return true;
        }
        @Override public void run(){
            Object bf=null;Method stop=null,destroy=null;boolean started=false,clean=true;
            try{
                try{android.os.Process.setThreadPriority(android.os.Process.THREAD_PRIORITY_BACKGROUND);}catch(Throwable ignored){}
                if(!s.active())return;
                if(!new File(MODEL).isFile())throw new IllegalStateException("model_missing");
                Class<?> c=Class.forName("com.sogou.speech.butterfly.BFASRJNIInterface",true,loader);
                Class<?> cb=Class.forName("com.sogou.speech.ssasr.Engine$Callback",false,loader);
                Method init=c.getMethod("init",String.class),start=c.getMethod("start",String.class,cb);
                Method feed=c.getMethod("processSoundData",short[].class,int.class);
                stop=c.getMethod("stop");destroy=c.getMethod("destroy");
                Object listener=Proxy.newProxyInstance(loader,new Class<?>[]{cb},(p,m,args)->{
                    String n=m.getName();
                    if("hashCode".equals(n))return System.identityHashCode(p);
                    if("equals".equals(n))return p==args[0];
                    if("toString".equals(n))return "SogouLiveCallback";
                    if("onAsrResult".equals(n)&&args!=null&&args.length==1)result(String.valueOf(args[0]));
                    return null;
                });
                bf=c.getDeclaredConstructor().newInstance();
                int rc=(Integer)init.invoke(bf,new JSONObject().put("service","local").put("lang","zh").put("local_butterfly_model_file_path",MODEL).toString());
                if(rc!=0)throw new IllegalStateException("init_rc_"+rc);
                if(!s.active())return;
                rc=(Integer)start.invoke(bf,"{}",listener);
                if(rc!=0)throw new IllegalStateException("start_rc_"+rc);
                started=true;s.engineStarted=true;Log.i(TAG,"LIVE_ENGINE_STARTED=1");
                int seq=0;
                while(s.active()){
                    short[] pcm=queue.poll(250,TimeUnit.MILLISECONDS);
                    if(pcm==null)continue;
                    queued.addAndGet(-pcm.length);
                    if(!s.active())break;
                    endSample+=pcm.length;
                    rc=(Integer)feed.invoke(bf,pcm,++seq);
                    if(rc!=0)throw new IllegalStateException("feed_rc_"+rc);
                }
            }catch(Throwable e){s.fail("engine_"+e.getClass().getSimpleName());}
            finally{
                if(started&&bf!=null)try{stop.invoke(bf);}catch(Throwable e){clean=false;}
                if(bf!=null&&destroy!=null)try{destroy.invoke(bf);}catch(Throwable e){clean=false;}
                queue.clear();s.engineReleased=true;
                Log.i(TAG,"LIVE_ENGINE_RELEASED="+(clean?1:0));
                Probe.releaseLiveEngine(clean);
            }
        }
        private synchronized void result(String raw){
            if(!s.active())return;
            try{
                JSONObject j=new JSONObject(raw);
                if(j.optInt("status",-1)!=0){s.fail("callback_status");return;}
                JSONArray rows=j.optJSONArray("result");if(rows==null)return;
                for(int i=0;i<rows.length();i++){
                    JSONObject row=rows.optJSONObject(i);if(row==null)continue;
                    if(!"local".equals(row.optString("service"))){s.fail("nonlocal_callback");return;}
                    String text=row.optString("text","").trim();
                    boolean fin=row.optBoolean("isbreak",false)||"1".equals(row.optString("isbreak"));
                    if(text.isEmpty()||text.length()>1024)continue;
                    long end=endSample,from=begin,now=SystemClock.elapsedRealtime();
                    if(fin){
                        if(end==lastFinalEnd&&text.equals(lastFinal))continue;
                        lastFinalEnd=end;lastFinal=text;begin=end;
                    }else{
                        if(now-lastPartialAt<250)continue;
                        lastPartialAt=now;
                    }
                    MAIN.post(()->render(s,text,from,end,fin));
                }
            }catch(Throwable e){s.fail("callback_parse");}
        }
    }
    // Status-only UI: do not change PCM, engine lifecycle, or original caption rendering.
    private static void updateStatus(){
        if(Looper.myLooper()!=Looper.getMainLooper())return;
        try{
            Object f=fragment.get();Activity a=activity.get();
            if(f==null||a==null||a.isDestroyed()||a.isFinishing())return;
            Object v=getView.invoke(f);
            if(!(v instanceof View))return;
            Session s=session;
            boolean eligible=s!=null||(recordState==3&&pausedEligible);
            String label=recordState==1&&s!=null&&!LiveLanguage.mandarin(s.route)&&!s.oem
                ?"当前语言暂不支持离线转写"
                :LiveCaptionStatus.label(recordState,eligible,s!=null&&s.oem,
                s!=null&&s.shown,s!=null&&s.failed,PowerPolicy.allowed(),
                s!=null&&s.engineStarted,s!=null&&s.engineReleased);
            STATUS.apply(a,(View)v,label);
        }catch(Throwable ignored){}
    }
    private static void showList(Object f){
        try{
            Activity a=activity.get();Object v=getView.invoke(f);
            if(a==null||!(v instanceof View))return;
            View root=(View)v;
            int list=a.getResources().getIdentifier("record_text_listView","id",a.getPackageName());
            View target=root.findViewById(list);if(list==0||target==null)return;
            target.setVisibility(View.VISIBLE);
            for(String name:new String[]{"toast_btn","toast_btn_text"}){
                int id=a.getResources().getIdentifier(name,"id",a.getPackageName());
                View x=id==0?null:root.findViewById(id);if(x!=null)x.setVisibility(View.GONE);
            }
        }catch(Throwable ignored){}
    }
    private static void render(Session s,String text,long from,long end,boolean fin){
        if(!s.active()||recordState!=1)return;
        Object f=fragment.get();
        if(f==null)return;
        try{
            Object view=getView.invoke(f);
            if(!(view instanceof View)||!((View)view).isShown())return;
            Object sentence=sentenceCtor.newInstance(text,"",from,end,fin);
            RENDERING.set(Boolean.TRUE);
            try{refresh.invoke(f,sentence,end/16L);}finally{RENDERING.remove();}
            s.shown=true;showList(f);
            int n=s.displayed.incrementAndGet();
            if(n==1||fin)Log.i(TAG,"LIVE_CAPTION_DISPLAYED="+n+" final="+fin);
        }catch(Throwable e){s.fail("render_"+e.getClass().getSimpleName());}
    }
    private LiveCaption(){}
}
