package org.sogoupromise.asrpoc;

import android.app.Activity;
import android.content.Context;
import android.os.*;
import android.view.*;
import android.widget.*;
import de.robv.android.xposed.*;
import org.json.*;
import java.io.*;
import java.lang.reflect.*;
import java.util.*;

/** E2 detail-only bridge. No OEM database writes, no alternate recording list. */
final class NativeDetailUi {
    interface Submit { boolean run(Activity a,HistoryImport.Entry entry); }
    private static final int ROOT=0x7f0a018b, BAR=0x7f0a0194, BUTTON=0x7f0a00fb,
        TIPS=0x7f0a0713, PROGRESS=0x7f0a0482, LIST=0x7f0a04f0,
        TOP=0x7f0a0377, BOTTOM=0x7f0a0388;
    private static final int TRANS_TEXT=0x7f1204de;
    private static final Map<Object,Controller> active=new WeakHashMap<>();
    private static Field detailSession,fragmentSessionId,sentenceList,fullTextParagraphs,currentListType;
    private static Method getActivity,getView,getSessionId,getRecognizePath,getInTrash,getSessionType,getSourceLanguage,getTargetLanguage;
    private static void log(String s){
        android.util.Log.i("SogouASRProbe",s);
        try{XposedBridge.class.getMethod("log",String.class).invoke(null,"SogouASRProbe "+s);}catch(Exception ignored){}
    }
    static void install(ClassLoader cl,Submit submit)throws Exception{
        Class<?> f=Class.forName("com.sogou.iot.b1pro.launcher.ui.record.recorddetail.RecordDetailFragment",false,cl);
        Class<?> s=Class.forName("com.sogou.iot.b1pro.launcher.db.Session",false,cl);
        detailSession=field(f,"detailSession");fragmentSessionId=field(f,"sessionId");
        sentenceList=field(f,"sentenceList");fullTextParagraphs=field(f,"fullTextParagraphs");currentListType=field(f,"currentListType");
        getActivity=f.getMethod("getActivity");getView=f.getMethod("getView");
        getSessionId=s.getMethod("getSessionId");getRecognizePath=s.getMethod("getRecognizePath");
        getInTrash=s.getMethod("getInTrash");getSessionType=s.getMethod("getSessionType");
        getSourceLanguage=s.getMethod("getSourceLanguage");getTargetLanguage=s.getMethod("getTargetLanguage");
        try{NativeTranscriptProjection.install(cl);}catch(Throwable e){log("Native transcript ABI unavailable: "+e.getClass().getSimpleName());}
        Method created=f.getDeclaredMethod("onViewCreated",View.class,Bundle.class);
        Method refresh=f.getDeclaredMethod("refreshView"),show=f.getDeclaredMethod("showTransView");
        Method destroyed=f.getDeclaredMethod("onDestroyView");
        Method deletion=f.getDeclaredMethod("showDeleteDialog");deletion.setAccessible(true);
        XposedBridge.hookMethod(deletion,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                Controller c=active.get(p.thisObject);if(c==null||c.nativeDeleteBypass)return;
                try{Key k=c.current();if(k==null||!c.live())return;
                    p.setResult(null);
                    NativeRecordDeletion.show(c.a,new NativeRecordDeletion.Target(){
                        @Override public HistoryImport.Entry resolve()throws Exception{for(HistoryImport.Entry e:HistoryImport.catalog(c.a.getApplicationContext()))if(k.matches(e))return e;return null;}
                        @Override public boolean live(){try{return c.live()&&k.same(c.current());}catch(Exception e){return false;}}
                        @Override public void nativeConfirmation()throws Exception{c.nativeDeleteBypass=true;try{deletion.invoke(c.fragment);}finally{c.nativeDeleteBypass=false;}}
                    });
                }catch(Throwable ignored){}
            }
        });
        XposedBridge.hookMethod(created,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                try{
                    Controller old=active.remove(p.thisObject);if(old!=null)old.close();
                    View v=(View)p.args[0];Activity a=(Activity)getActivity.invoke(p.thisObject);
                    if(a==null||v==null||v.getId()!=ROOT||!(v instanceof ViewGroup)||
                        !"androidx.constraintlayout.widget.ConstraintLayout".equals(v.getClass().getName()))return;
                    Controller c=new Controller(a,(ViewGroup)v,p.thisObject,submit);active.put(p.thisObject,c);c.start();
                }catch(Throwable e){log("v0.15.1 detail attach refused: "+e.getClass().getSimpleName());}
            }
        });
        XC_MethodHook update=new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                Controller c=active.get(p.thisObject);if(c!=null)c.rebind();
            }
        };
        XposedBridge.hookMethod(refresh,update);XposedBridge.hookMethod(show,update);
        XposedBridge.hookMethod(destroyed,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                Controller c=active.remove(p.thisObject);if(c!=null)c.close();
            }
        });
    }
    private static Field field(Class<?> c,String n)throws Exception{Field f=c.getDeclaredField(n);f.setAccessible(true);return f;}
    private static String str(Object o){return o==null?"":String.valueOf(o);}
    private static boolean empty(Object o){return o instanceof Collection&&((Collection<?>)o).isEmpty();}
    private static final class Key {
        final String id,path;final long size,mtime;
        Key(String i,String p,long n,long m){id=i;path=p;size=n;mtime=m;}
        boolean same(Key o){return o!=null&&id.equals(o.id)&&path.equals(o.path)&&size==o.size&&mtime==o.mtime;}
        boolean matches(HistoryImport.Entry e){return e!=null&&id.equals(e.id)&&path.equals(e.path)&&size==e.size&&mtime==e.mtime;}
    }
    private static final class State {
        final HistoryImport.Entry entry;final String phase,info,transcript;final int percent;
        final JSONObject report;
        State(HistoryImport.Entry e,String p,String i,String t,int n){this(e,p,i,t,n,null);}
        State(HistoryImport.Entry e,String p,String i,String t,int n,JSONObject r){entry=e;phase=p;info=i;transcript=t;percent=n;report=r;}
    }
    private static final class Controller {
        final Activity a;final ViewGroup root;final Object fragment;final Submit submit;
        final Button button;final TextView tips;final ProgressBar progress;final View bar,list;
        final Handler handler=new Handler(Looper.getMainLooper());
        final String originalLabel;final CharSequence originalTips;
        final NativeSummaryPicker summaryPicker;
        final NativeRecordTabs recordTabs;
        boolean closed,reading,owned,preparing;long submittedAt;Key key;State state;
        boolean projecting,nativeDeleteBypass;
        final Runnable tick=this::poll;
        Controller(Activity a,ViewGroup r,Object f,Submit s)throws Exception{
            this.a=a;root=r;fragment=f;submit=s;
            View b=r.findViewById(BUTTON),t=r.findViewById(TIPS),p=r.findViewById(PROGRESS);
            bar=r.findViewById(BAR);list=r.findViewById(LIST);
            if(!(b instanceof Button)||!(t instanceof TextView)||!(p instanceof ProgressBar)||bar==null||
                list==null||list.getParent()!=r||b.getParent()!=bar)throw new IOException("Unexpected detail layout");
            button=(Button)b;tips=(TextView)t;progress=(ProgressBar)p;
            originalLabel=r.getResources().getString(TRANS_TEXT);
            if(!"立即转写".equals(originalLabel.trim()))throw new IOException("Unexpected transfer label");
            originalTips=tips.getText();
            recordTabs=new NativeRecordTabs(a,root,bar,list);
            summaryPicker=new NativeSummaryPicker(a,root,list,new NativeSummaryPicker.Source(){
                @Override public String identity()throws Exception{Key k=current();return k==null?null:k.id+"\n"+k.path+"\n"+k.size+"\n"+k.mtime;}
                @Override public HistoryImport.Entry resolve(String id)throws Exception{
                    for(HistoryImport.Entry e:HistoryImport.catalog(a.getApplicationContext())){
                        String candidate=e.id+"\n"+e.path+"\n"+e.size+"\n"+e.mtime;
                        if(candidate.equals(id))return e;
                    }
                    return null;
                }
                @Override public boolean live(String id){try{return Controller.this.live()&&id.equals(identity());}catch(Exception e){return false;}}
            });
        }
        void start(){handler.post(tick);}
        void close(){closed=true;handler.removeCallbacksAndMessages(null);summaryPicker.close();recordTabs.close();removeTranscript();}
        boolean live(){
            PowerManager pm=(PowerManager)a.getSystemService(Context.POWER_SERVICE);
            return !closed&&!a.isFinishing()&&!a.isDestroyed()&&root.isAttachedToWindow()&&root.isShown()
                &&root.getWindowVisibility()==View.VISIBLE&&pm!=null&&pm.isInteractive();
        }
        Key current()throws Exception{
            if(getView.invoke(fragment)!=root)return null;
            Object s=detailSession.get(fragment);
            if(s==null)return null;
            long sid=((Number)getSessionId.invoke(s)).longValue();
            if(sid<=0||sid!=fragmentSessionId.getLong(fragment)||((Number)getInTrash.invoke(s)).intValue()!=0)return null;
            if(!"Shorthand".equals(str(getSessionType.invoke(s))))return null;
            String language=str(getSourceLanguage.invoke(s)).toLowerCase(Locale.ROOT);
            if(!language.isEmpty()&&!language.startsWith("zh"))return null;
            String target=str(getTargetLanguage.invoke(s));
            if(!target.isEmpty()&&!target.equalsIgnoreCase("null")&&!target.toLowerCase(Locale.ROOT).startsWith("zh"))return null;
            String p=str(getRecognizePath.invoke(s));
            if(!p.startsWith("/"))return null;
            File file=new File(p).getCanonicalFile();if(!file.isFile())return null;
            return new Key(Long.toString(sid),file.getPath(),file.length(),file.lastModified());
        }
        boolean canOwn(){
            return bar.getVisibility()==View.VISIBLE&&button.getVisibility()==View.VISIBLE&&
                (originalLabel.contentEquals(button.getText())||(owned&&Arrays.asList("查看文字","转写中","未完成","准备中","等待云端").contains(button.getText().toString())));
        }
        void rebind(){
            if(closed)return;
            try{summaryPicker.bind();if(canOwn())bind();}catch(Throwable ignored){}
        }
        void bind(){
            owned=true;button.setOnClickListener(v->click());render();
        }
        void poll(){
            if(closed)return;
            handler.postDelayed(tick,2000L);
            if(!live())return;
            try{
                summaryPicker.bind();
                if(!canOwn()&&!NativeTranscriptProjection.isProjected(fragment)&&!recordTabs.attached())return;
                if(!owned&&canOwn())bind();
                Key now=current();
                if(now==null){
                    recordTabs.reset();key=null;state=null;preparing=false;removeTranscript();
                    setTextIfChanged(button,originalLabel);setTextIfChanged(tips,"本地中文转写 · 等待有效录音");return;
                }
                if(!now.same(key)){recordTabs.reset();key=now;state=null;preparing=false;removeTranscript();}
                // A confirmed local result is immutable in this pairing-only build.
                // Do not reparse a long transcript and scan every historical job every 2s.
                if(state!=null&&"done".equals(state.phase)&&now.matches(state.entry)){if(recordTabs.attached())recordTabs.bind(state.entry,true);else render();return;}
                if(reading)return;
                reading=true;final Key snapshot=now;
                Thread worker=new Thread(()->{
                    State loaded=null;
                    try{loaded=read(snapshot);}
                    catch(Exception ignored){}
                    final State answer=loaded;
                    handler.post(()->{
                        reading=false;
                        if(closed||!live())return;
                        try{
                            if(!snapshot.same(current())||!snapshot.same(key))return;
                            state=answer;
                            if(answer!=null&&(!"idle".equals(answer.phase)||(!"本地离线转写".equals(answer.info)&&SystemClock.elapsedRealtime()-submittedAt>2000L)))preparing=false;
                            if(preparing&&SystemClock.elapsedRealtime()-submittedAt>120000L)preparing=false;
                            if(canOwn()){render();if(answer!=null&&answer.entry!=null)marker("ready-v151-ui.txt","session_id="+snapshot.id+" pid="+android.os.Process.myPid());}
                        }catch(Throwable ignored){}
                    });
                },"SogouDetailRead");worker.setPriority(Thread.MIN_PRIORITY);worker.start();
            }catch(Throwable ignored){removeTranscript();}
        }
        State read(Key k)throws Exception{
            HistoryImport.Entry entry=null;
            for(HistoryImport.Entry e:HistoryImport.catalog(a.getApplicationContext()))if(k.matches(e)){entry=e;break;}
            if(entry==null)return new State(null,"blocked","未找到对应的本地录音","",0);
            File q=new File(a.getFilesDir(),"sogoupromise-asr-poc/queue-v11");
            File j=HistoryImport.associated(q,entry);
            if(j==null){
                JSONObject agent;
                try{agent=AgentProbe.request(new JSONObject().put("op","status"));}
                catch(Exception e){return new State(entry,"blocked","后台服务暂不可用","",0);}
                JSONObject task=AutoDispatch.find(agent,entry);
                if(task!=null){
                    String phase=task.optString("state");
                    if("waiting_cloud".equals(phase))return new State(entry,"cloud_wait","等待云端服务接入","",0);
                    if("pending_local".equals(phase))return new State(entry,"pending","已加入本地转写队列","",0);
                    if("duplicate_audio".equals(phase))return new State(entry,"failed","已有相同音频任务","",0);
                    return new State(entry,"failed","任务结果暂不可用","",0);
                }
                JSONObject last=HistoryImport.readJson(new File(q,"history-v15-last-submit.json"));
                if(last!=null&&last.optJSONArray("records")!=null){
                    JSONArray rows=last.getJSONArray("records");
                    for(int i=0;i<rows.length();i++){JSONObject x=rows.getJSONObject(i);if(!entry.id.equals(x.optString("session_id")))continue;
                        if("error".equals(x.optString("status")))return new State(entry,"idle","准备失败 · 可重试","",0);
                        if("duplicate_audio".equals(x.optString("status")))return new State(entry,"idle","已有相同音频任务","",0);
                    }
                }
                return new State(entry,"idle","cloud".equals(agent.getJSONObject("config").optString("engine"))?"云端转写":"本地离线转写","",0);
            }
            JSONObject r=HistoryImport.readJson(new File(j,"result.json"));
            if(r!=null){
                if("all_segments_confirmed".equals(r.optString("status"))){
                    JSONObject source=HistoryImport.readJson(new File(j,"history-source.json"));
                    if(source==null||!source.optString("normalized_sha256").matches("[a-f0-9]{64}")||
                       !source.optString("normalized_sha256").equals(r.optString("input_sha256"))||
                       source.optLong("normalized_samples",0)<=0||
                       !j.getName().endsWith("-"+source.optString("normalized_sha256")))
                        return new State(entry,"failed","转写结果身份待核实","",0);
                    return new State(entry,"done","本地离线转写完成",r.optString("transcript"),100,r);
                }
                return new State(entry,"failed","转写未完成 · 保留检查点","",0);
            }
            JSONObject p=HistoryImport.readJson(new File(j,"progress.json"));
            if(p==null)return new State(entry,"pending","等待转写","",0);
            long total=p.optLong("audio_ms"),done=p.optLong("confirmed_audio_ms");
            int pct=total>0?(int)Math.max(0,Math.min(100,done*100/total)):0;
            String phase=p.optString("status");
            String info="running".equals(phase)?"正在转写": "waiting_for_idle".equals(phase)?"录音优先 · 暂停":
                ("power_deferred".equals(phase)||"power_unavailable".equals(phase))?"电源保护 · 暂停":"等待恢复";
            return new State(entry,"pending",info,"",pct);
        }
        void click(){
            try{
                Key now=current();
                if(!canOwn()||now==null||state==null||!now.same(key)||!now.matches(state.entry)){
                    toast("当前录音尚未准备好，请稍后再试");return;
                }
                if("done".equals(state.phase)){showTranscript();return;}
                if("pending".equals(state.phase)){AutoDispatch.schedule(1000);toast(state.info);return;}
                if(!"idle".equals(state.phase)||preparing){toast(state.info);return;}
                if(!submit.run(a,state.entry)){toast("任务正在运行或电源保护中，请稍后再试");return;}
                preparing=true;submittedAt=SystemClock.elapsedRealtime();render();marker("ready-v151-click.txt","session_id="+now.id+" pid="+android.os.Process.myPid());
                log("v0.15.1 native detail accepted explicit request");
            }catch(Throwable e){toast("无法安全提交，请重新打开详情");}
        }
        void toast(String t){Toast.makeText(a,t,Toast.LENGTH_SHORT).show();}
        void setTextIfChanged(TextView view,String text){if(!text.contentEquals(view.getText()))view.setText(text);}
        void setProgressIfChanged(int value){if(progress.getProgress()!=value)progress.setProgress(value);}
        void render(){
            if(closed||!owned||!canOwn())return;
            if(state==null){setTextIfChanged(button,originalLabel);setTextIfChanged(tips,"正在读取录音");return;}
            String phase=state.phase;
            if(preparing){setTextIfChanged(button,"准备中");setTextIfChanged(tips,"正在提交转写任务");setProgressIfChanged(0);return;}
            setTextIfChanged(tips,state.info+("pending".equals(phase)?" "+state.percent+"%":""));
            setProgressIfChanged(state.percent);
            setTextIfChanged(button,"done".equals(phase)?"查看文字":"pending".equals(phase)?"转写中":"cloud_wait".equals(phase)?"等待云端":"failed".equals(phase)?"未完成":originalLabel);
            if("done".equals(phase))showTranscript();else removeTranscript();
        }
        void showTranscript(){
            if(projecting)return;
            try{
                Object type=currentListType.get(fragment);
                if(type!=null&&!"FullText".equals(str(type)))return;
                if(state==null||!"done".equals(state.phase)||state.entry==null||key==null)return;
                projecting=true;
                if(NativeTranscriptProjection.display(fragment,state.report,key.id,state.entry.duration)){
                    marker("native-paragraph-preview.txt","session_id="+key.id+" projection_submitted");
                    recordTabs.bind(state.entry,true);
                }
            }catch(Throwable e){log("Native transcript projection refused: "+e.getClass().getSimpleName());}
            finally{projecting=false;}
        }
        void removeTranscript(){NativeTranscriptProjection.clear(fragment);}
        void marker(String name,String value){
            // Tiny diagnostic only; no text or recording content in marker.
            File file=new File(a.getFilesDir(),"sogoupromise-asr-poc/"+name);
            try{if(file.isFile()&&name.equals("ready-v151-ui.txt"))return;
                try(FileOutputStream out=new FileOutputStream(file)){out.write((value+"\n").getBytes("UTF-8"));}}
            catch(IOException ignored){}
        }
    }
}
