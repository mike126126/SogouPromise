package org.sogoupromise.asrpoc;

import android.content.Context;
import android.os.*;
import android.view.*;
import android.widget.TextView;
import de.robv.android.xposed.*;
import org.json.*;
import java.io.*;
import java.lang.ref.WeakReference;
import java.lang.reflect.*;
import java.util.*;

/** E2: read-only overlay on the original list status label. No new views or OEM DB writes. */
final class NativeListStatus {
    private static final String FRAGMENT="com.sogou.iot.b1pro.launcher.ui.record.RecordListFragment";
    private static final int STATUS=0x7f0a0274,TIPS=0x7f0a0272,UNTRANS=0x7f1204fc;
    private static final Handler MAIN=new Handler(Looper.getMainLooper());
    private static final WeakHashMap<View,Row> rows=new WeakHashMap<>();
    private static final ThreadLocal<Binding> binding=new ThreadLocal<>();
    private static WeakReference<View> listRoot=new WeakReference<>(null);
    private static boolean visible,reading,dirty;
    private static Method getView,getStatusView,getTipsTextView,sessionId,recognizePath,inTrash,sessionType;
    private static final Map<String,Cached> finished=new LinkedHashMap<String,Cached>(32,0.75f,true){
        @Override protected boolean removeEldestEntry(Map.Entry<String,Cached> e){return size()>128;}
    };
    private static final class Cached{
        final long size,mtime;final String label;
        Cached(File f,String label){size=f.length();mtime=f.lastModified();this.label=label;}
    }
    private static final class Binding{
        final Object adapter,holder;Object session;boolean conflict;
        Binding(Object a,Object h){adapter=a;holder=h;}
        void accept(Object s){if(session!=null&&session!=s)conflict=true;else session=s;}
    }
    private static final class Row{
        final WeakReference<View> view;
        final WeakReference<TextView> label;
        final String id,path;
        CharSequence original;
        String applied;
        Row(View v,TextView l,String i,String p){view=new WeakReference<>(v);label=new WeakReference<>(l);id=i;path=p;original=l.getText();}
        void restore(){
            TextView t=label.get();
            if(t!=null&&applied!=null&&applied.contentEquals(t.getText()))t.setText(original);
            applied=null;
        }
    }
    private static final Runnable REFRESH=()->refresh();
    private static void log(String s){
        try{XposedBridge.class.getMethod("log",String.class).invoke(null,"SogouASRProbe "+s);}
        catch(Exception ignored){}
    }
    static void install(ClassLoader cl)throws Exception{
        Class<?> f=Class.forName(FRAGMENT,false,cl);
        Class<?> a=Class.forName(FRAGMENT+"$RecordListAdapters",false,cl);
        Class<?> h=Class.forName(FRAGMENT+"$RecordListViewHolder",false,cl);
        Class<?> vh=Class.forName("androidx.recyclerview.widget.RecyclerView$ViewHolder",false,cl);
        Class<?> s=Class.forName("com.sogou.iot.b1pro.launcher.db.Session",false,cl);
        Class<?> c5=Class.forName(a.getName()+"$onBindViewHolder$5",false,cl);
        Class<?> c6=Class.forName(a.getName()+"$onBindViewHolder$6",false,cl);
        getView=h.getMethod("getView");getStatusView=h.getMethod("getStatusView");getTipsTextView=h.getMethod("getTipsTextView");
        sessionId=s.getMethod("getSessionId");recognizePath=s.getMethod("getRecognizePath");
        inTrash=s.getMethod("getInTrash");sessionType=s.getMethod("getSessionType");
        Constructor<?> k5=c5.getDeclaredConstructor(a,s,int.class);
        Constructor<?> k6=c6.getDeclaredConstructor(a,int.class,s,vh);
        Method bind=a.getDeclaredMethod("onBindViewHolder",vh,int.class);
        Method created=f.getDeclaredMethod("onViewCreated",View.class,Bundle.class);
        Method resume=f.getDeclaredMethod("onResume"),pause=f.getDeclaredMethod("onPause"),destroy=f.getDeclaredMethod("onDestroyView");
        // The actual Session passed to the OEM row's click listeners is authoritative.
        // No memo-offset arithmetic or title-based matching.
        XposedBridge.hookMethod(k5,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                Binding b=binding.get();if(b!=null&&b.adapter==p.args[0])b.accept(p.args[1]);
            }
        });
        XposedBridge.hookMethod(k6,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                Binding b=binding.get();if(b!=null&&b.adapter==p.args[0]&&b.holder==p.args[3])b.accept(p.args[2]);
            }
        });
        XposedBridge.hookMethod(bind,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                binding.remove();
                try{
                    if(!h.isInstance(p.args[0])||Looper.myLooper()!=Looper.getMainLooper())return;
                    View v=(View)getView.invoke(p.args[0]);Row old=rows.remove(v);if(old!=null)old.restore();
                    binding.set(new Binding(p.thisObject,p.args[0]));
                }catch(Throwable ignored){}
            }
            @Override protected void afterHookedMethod(MethodHookParam p){
                Binding b=binding.get();binding.remove();
                if(b==null||b.adapter!=p.thisObject||b.holder!=p.args[0]||b.session==null||b.conflict)return;
                try{
                    Object session=b.session;
                    if(!"Shorthand".equals(String.valueOf(sessionType.invoke(session)))||((Number)inTrash.invoke(session)).intValue()!=0)return;
                    long id=((Number)sessionId.invoke(session)).longValue();Object raw=recognizePath.invoke(session);
                    if(id<=0||!(raw instanceof String)||!((String)raw).startsWith("/"))return;
                    View v=(View)getView.invoke(b.holder);
                    TextView status=(TextView)getStatusView.invoke(b.holder),tips=(TextView)getTipsTextView.invoke(b.holder);
                    if(status.getId()!=STATUS||tips.getId()!=TIPS)return;
                    String untrans=v.getResources().getString(UNTRANS);
                    TextView target=isUntrans(status,untrans)?status:isUntrans(tips,untrans)?tips:null;
                    if(target==null)return;
                    rows.put(v,new Row(v,target,Long.toString(id),(String)raw));changed();
                }catch(Throwable e){log("v0.17.1 list row refused: "+e.getClass().getSimpleName());}
            }
        });
        XposedBridge.hookMethod(created,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                View v=(View)p.args[0];listRoot=new WeakReference<>(v);visible=true;
                v.getViewTreeObserver().addOnWindowFocusChangeListener(hasFocus->{if(hasFocus&&listRoot.get()==v)changed();});
                changed();
            }
        });
        XposedBridge.hookMethod(resume,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){visible=true;changed();}
        });
        XposedBridge.hookMethod(pause,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){visible=false;MAIN.removeCallbacks(REFRESH);}
        });
        XposedBridge.hookMethod(destroy,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                visible=false;listRoot.clear();rows.clear();MAIN.removeCallbacks(REFRESH);
            }
        });
        log("v0.17.1 native list hook installed");
    }
    private static boolean isUntrans(TextView v,String original){
        return v!=null&&(original.contentEquals(v.getText())||"未转写".contentEquals(v.getText()));
    }
    static void changed(){
        if(Looper.myLooper()!=Looper.getMainLooper()){MAIN.post(()->changed());return;}
        dirty=true;
        if(visible&&!reading){
            MAIN.removeCallbacks(REFRESH);MAIN.postDelayed(REFRESH,300);
        }
    }
    private static boolean belongs(View v,View root){
        if(v==null||root==null)return false;
        for(View x=v;x!=null;){if(x==root)return true;ViewParent p=x.getParent();x=p instanceof View?(View)p:null;}
        return false;
    }
    private static boolean active(View root){
        if(!visible||root==null||!root.isAttachedToWindow()||!root.isShown()||root.getWindowVisibility()!=View.VISIBLE)return false;
        PowerManager pm=(PowerManager)root.getContext().getSystemService(Context.POWER_SERVICE);
        return pm!=null&&pm.isInteractive();
    }
    private static void refresh(){
        View root=listRoot.get();
        if(reading||!active(root)||!dirty)return;
        dirty=false;
        ArrayList<Row> batch=new ArrayList<>();
        for(Row row:rows.values()){
            View v=row.view.get();TextView label=row.label.get();
            if(v!=null&&label!=null&&v.isShown()&&v.isAttachedToWindow()&&belongs(v,root))batch.add(row);
        }
        if(batch.isEmpty())return;
        reading=true;Context app=root.getContext().getApplicationContext();
        Thread worker=new Thread(()->{
            Map<Row,String> updates=new IdentityHashMap<>();
            try{
                Map<String,HistoryImport.Entry> entries=new HashMap<>();
                for(HistoryImport.Entry e:HistoryImport.catalog(app))entries.put(e.id,e);
                JSONObject agent=null;try{agent=AgentProbe.request(new JSONObject().put("op","status"));}catch(Exception ignored){}
                File q=new File(app.getFilesDir(),"sogoupromise-asr-poc/queue-v11");
                for(Row row:batch){
                    try{
                        HistoryImport.Entry e=entries.get(row.id);
                        if(e==null||!new File(row.path).getCanonicalPath().equals(e.path))continue;
                        String label=resolve(q,e,agent);
                        if(label!=null)updates.put(row,label);
                    }catch(Exception ignored){}
                }
            }catch(Exception e){log("v0.17.1 list refresh deferred: "+e.getClass().getSimpleName());}
            MAIN.post(()->{
                try{
                    View current=listRoot.get();
                    if(current!=root||!active(current))return;
                    for(Row row:batch){
                        View v=row.view.get();TextView t=row.label.get();
                        if(v==null||t==null||rows.get(v)!=row||!belongs(v,current)||!v.isShown())continue;
                        String value=updates.get(row);
                        if(value==null){row.restore();continue;}
                        if(row.applied==null){
                            if(!isUntrans(t,t.getResources().getString(UNTRANS)))continue;
                            row.original=t.getText();
                        }else if(!row.applied.contentEquals(t.getText())){
                            row.applied=null;if(!isUntrans(t,t.getResources().getString(UNTRANS)))continue;
                            row.original=t.getText();
                        }
                        String label=row.original.toString().startsWith("(")?"("+value+")":value;
                        if(!label.contentEquals(t.getText()))t.setText(label);
                        row.applied=label;
                        if("已转写".equals(value))marker(app,row.id,t.getId());
                    }
                }finally{reading=false;if(dirty)changed();}
            });
        },"SogouListStatus");
        worker.setPriority(Thread.MIN_PRIORITY);worker.start();
    }
    private static String resolve(File queue,HistoryImport.Entry e,JSONObject agent)throws Exception{
        File job=HistoryImport.associated(queue,e);
        if(job!=null){
            File file=new File(job,"result.json"),bak=new File(file.getPath()+".bak");
            File actual=bak.isFile()?bak:file;
            if(actual.isFile()){
                String key=actual.getPath();Cached old=finished.get(key);
                if(old!=null&&old.size==actual.length()&&old.mtime==actual.lastModified())return old.label;
                JSONObject r=HistoryImport.readJson(file);
                if(r==null)return null;
                String label="all_segments_confirmed".equals(r.optString("status"))?"已转写":"转写失败";
                if("已转写".equals(label)){
                    JSONObject m=HistoryImport.readJson(new File(job,"history-source.json"));
                    if(m==null||!m.optString("normalized_sha256").equals(r.optString("input_sha256"))
                        ||m.optLong("normalized_samples",0)<=0||!job.getName().endsWith("-"+m.optString("normalized_sha256")))return null;
                }
                finished.put(key,new Cached(actual,label));return label;
            }
            JSONObject p=HistoryImport.readJson(new File(job,"progress.json"));
            if(p==null)return "等待转写";
            String status=p.optString("status");
            if("running".equals(status))return "转写中";
            if("waiting_for_idle".equals(status))return "录音优先";
            if("power_deferred".equals(status)||"power_unavailable".equals(status))return "电源保护";
            return "等待转写";
        }
        if(agent!=null){
            JSONObject task=AutoDispatch.find(agent,e);
            if(task!=null)switch(task.optString("state")){
                case "pending_local":return "等待转写";
                case "waiting_cloud":return "等待云端";
                case "local_failed":return "转写失败";
                case "duplicate_audio":return "已有任务";
                // Never advertise completion if the corresponding result is absent.
                case "local_done":return "结果待恢复";
                default:return null;
            }
        }
        return null;
    }
    private static final Set<String> marked=new HashSet<>();
    private static void marker(Context app,String id,int viewId){
        if(marked.size()>=128||!marked.add(id))return;
        // Diagnostic only; do not write any user content or OEM records.
        final String line=id+" "+Integer.toHexString(viewId)+" "+android.os.Process.myPid()+"\n";
        Thread t=new Thread(()->{
            try(FileOutputStream out=new FileOutputStream(new File(app.getFilesDir(),"sogoupromise-asr-poc/list-v171-applied.log"),true)){
                out.write(line.getBytes("UTF-8"));
            }catch(IOException ignored){}
        },"SogouListMarker");t.setPriority(Thread.MIN_PRIORITY);t.start();
    }
}
