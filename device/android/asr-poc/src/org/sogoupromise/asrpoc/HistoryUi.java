package org.sogoupromise.asrpoc;

import android.app.*;
import android.content.Context;
import android.os.Bundle;
import android.view.*;
import android.widget.*;
import de.robv.android.xposed.*;
import org.json.*;
import java.io.*;
import java.lang.reflect.*;
import java.util.*;

final class HistoryUi {
    interface Submit {boolean run(Activity a,List<String> ids);}
    private static final String ENTRY="搜狗之约·离线转写";
    static void install(ClassLoader cl,Submit submit)throws Exception{
        Class<?> c=Class.forName("com.sogou.iot.b1pro.launcher.ui.record.RecordListFragment",false,cl);
        Method m=c.getDeclaredMethod("onViewCreated",View.class,Bundle.class);
        XposedBridge.hookMethod(m,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                try{
                    View view=(View)p.args[0];
                    Activity a=(Activity)c.getMethod("getActivity").invoke(p.thisObject);
                    if(a==null||!(view instanceof ViewGroup)||view.getId()!=0x7f0a018c)return;
                    ViewGroup root=(ViewGroup)view;
                    if(!"androidx.constraintlayout.widget.ConstraintLayout".equals(root.getClass().getName()))return;
                    if(root.findViewWithTag(ENTRY)!=null)return;
                    View header=root.findViewById(0x7f0a0195),list=root.findViewById(0x7f0a055d);
                    if(header==null||list==null||header.getParent()!=root||list.getParent()!=root)return;
                    Class<?> params=list.getLayoutParams().getClass();
                    Field top=params.getField("topToBottom"),start=params.getField("startToStart"),end=params.getField("endToEnd");
                    if(top.getInt(list.getLayoutParams())!=header.getId())return;
                    ArrayList<View> linked=new ArrayList<>();
                    for(int i=0;i<root.getChildCount();i++){
                        View child=root.getChildAt(i);
                        if(params.isInstance(child.getLayoutParams())&&top.getInt(child.getLayoutParams())==header.getId())linked.add(child);
                    }
                    Button button=new Button(a);
                    button.setText(ENTRY);button.setTextSize(14);button.setAllCaps(false);
                    button.setTag(ENTRY);button.setId(View.generateViewId());
                    ViewGroup.LayoutParams lp=(ViewGroup.LayoutParams)params.getConstructor(int.class,int.class).newInstance(0,-2);
                    top.setInt(lp,header.getId());start.setInt(lp,0);end.setInt(lp,0);
                    button.setOnClickListener(v->open(a,submit,false));
                    root.addView(button,lp);
                    try{
                        for(View child:linked){ViewGroup.LayoutParams cp=child.getLayoutParams();top.setInt(cp,button.getId());child.setLayoutParams(cp);}
                    }catch(Throwable e){
                        for(View child:linked){ViewGroup.LayoutParams cp=child.getLayoutParams();top.setInt(cp,header.getId());child.setLayoutParams(cp);}
                        root.removeView(button);throw e;
                    }
                    android.util.Log.i("SogouASRProbe","v0.15 record list entry attached");
                    File marker=new File(a.getFilesDir(),"sogoupromise-asr-poc/ready-v15-ui.txt");
                    try(FileOutputStream out=new FileOutputStream(marker)){out.write(("v0.15 ui pid="+android.os.Process.myPid()+"\n").getBytes("UTF-8"));}
                    XposedBridge.class.getMethod("log",String.class).invoke(null,"SogouASRProbe v0.15 record list entry attached");
                }catch(Throwable e){android.util.Log.w("SogouASRProbe","History UI attachment failed",e);}
            }
        });
    }
    private static File queue(Activity a){return new File(a.getFilesDir(),"sogoupromise-asr-poc/queue-v11");}
    private static final class Item{
        final HistoryImport.Entry e;final String status;final boolean available;final File job;
        Item(HistoryImport.Entry r,File j,String s,boolean x){e=r;job=j;status=s;available=x;}
    }
    private static String status(File j)throws Exception{
        if(j==null)return "未提交";
        JSONObject r=HistoryImport.readJson(new File(j,"result.json"));
        if(r!=null)return "all_segments_confirmed".equals(r.optString("status"))?"已转写":"转写失败 / 已结束";
        JSONObject p=HistoryImport.readJson(new File(j,"progress.json"));
        if(p==null)return "等待转写";
        String state=p.optString("status");long done=p.optLong("confirmed_audio_ms"),total=p.optLong("audio_ms");
        String percent=total>0?" "+Math.min(100,done*100/total)+"%":"";
        if("running".equals(state))return "正在转写"+percent;
        if("waiting_for_idle".equals(state))return "录音优先 · 暂停"+percent;
        if("power_deferred".equals(state)||"power_unavailable".equals(state))return "电源保护 · 暂停"+percent;
        if("deferred".equals(state))return "等待恢复"+percent;
        return "等待转写"+percent;
    }
    private static String duration(long ms){return String.format(Locale.US,"%d:%02d",Math.max(0,ms)/60000,Math.max(0,ms)/1000%60);}
    private static boolean live(Activity a){return !a.isFinishing()&&!a.isDestroyed();}
    private static void message(Activity a,String title,String text){
        if(live(a))new AlertDialog.Builder(a).setTitle(title).setMessage(text).setPositiveButton("关闭",null).show();
    }
    private static void open(Activity a,Submit submit,boolean batch){
        final File root=queue(a);
        new Thread(()->{
            try{
                JSONObject last=HistoryImport.readJson(new File(root,"history-v15-last-submit.json"));
                Map<String,String> failures=new HashMap<>();
                if(last!=null&&last.optJSONArray("records")!=null){JSONArray rr=last.getJSONArray("records");for(int i=0;i<rr.length();i++){JSONObject x=rr.getJSONObject(i);String state=x.optString("status");if("error".equals(state)||"duplicate_audio".equals(state))failures.put(x.optString("session_id"),"error".equals(state)?"准备失败，可重试":"已有相同音频");}}
                List<Item> items=new ArrayList<>();
                for(HistoryImport.Entry e:HistoryImport.catalog(a.getApplicationContext())){
                    File j=HistoryImport.associated(root,e);
                    if(batch&&j!=null)continue;
                    items.add(new Item(e,j,j==null&&failures.containsKey(e.id)?failures.get(e.id):status(j),j==null));
                }
                a.runOnUiThread(()->{if(live(a))show(a,submit,batch,items,last);});
            }catch(Exception e){a.runOnUiThread(()->message(a,"读取失败",e.toString()));}
        },"SogouHistoryCatalog").start();
    }
    private static void show(Activity a,Submit submit,boolean batch,List<Item> items,JSONObject last){
        CharSequence[] labels=new CharSequence[items.size()];
        for(int i=0;i<items.size();i++){
            Item x=items.get(i);labels[i]=x.e.title+"  "+duration(x.e.duration)+"\n"+x.status;
        }
        AlertDialog.Builder b=new AlertDialog.Builder(a).setTitle(batch?"批量离线转写（最多5条）":"离线转写 · 本地中文");
        if(items.isEmpty()){b.setMessage("没有符合条件的录音").setPositiveButton("关闭",null).show();return;}
        if(batch){
            boolean[] checked=new boolean[items.size()];
            b.setMultiChoiceItems(labels,checked,(d,i,v)->checked[i]=v)
                .setPositiveButton("提交",(d,w)->{
                    List<String> ids=new ArrayList<>();
                    for(int i=0;i<checked.length;i++)if(checked[i])ids.add(items.get(i).e.id);
                    request(a,submit,ids);
                }).setNegativeButton("取消",null);
        }else{
            b.setItems(labels,(d,i)->detail(a,submit,items.get(i)))
                .setPositiveButton("批量转写",(d,w)->open(a,submit,true))
                .setNegativeButton("关闭",null)
                .setNeutralButton("刷新",(d,w)->open(a,submit,false));
        }
        b.show();
    }
    private static void detail(Activity a,Submit submit,Item item){
        if(item.job==null){
            new AlertDialog.Builder(a).setTitle(item.e.title).setMessage("时长 "+duration(item.e.duration)+"\n使用设备内置中文模型离线转写。")
                .setPositiveButton("开始离线转写",(d,w)->request(a,submit,Collections.singletonList(item.e.id)))
                .setNegativeButton("返回",(d,w)->open(a,submit,false)).show();return;
        }
        new Thread(()->{
            try{
                JSONObject r=HistoryImport.readJson(new File(item.job,"result.json"));
                String text;
                if(r!=null&&"all_segments_confirmed".equals(r.optString("status"))){
                    text=r.optString("transcript");if(text.isEmpty())text="未识别到文字";
                }else text=status(item.job);
                final String value=text;
                a.runOnUiThread(()->{if(live(a))new AlertDialog.Builder(a).setTitle(item.e.title).setMessage(value)
                    .setPositiveButton("返回列表",(d,w)->open(a,submit,false)).setNegativeButton("关闭",null).show();});
            }catch(Exception e){a.runOnUiThread(()->message(a,"读取失败",e.toString()));}
        },"SogouHistoryDetail").start();
    }
    private static void request(Activity a,Submit submit,List<String> ids){
        if(ids.isEmpty()||ids.size()>5){message(a,"请选择","每次提交1至5条录音。");return;}
        if(!submit.run(a,ids)){message(a,"暂不可提交","有转写任务正在运行，或录音保护未解除。请稍后再试。");return;}
        Toast.makeText(a,"已开始准备离线转写，请稍后刷新列表",Toast.LENGTH_LONG).show();
        open(a,submit,false);
    }
}
