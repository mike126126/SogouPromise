package org.sogoupromise.asrpoc;

import android.app.Activity;
import android.app.AlertDialog;
import android.os.Handler;
import android.os.Looper;
import android.view.View;
import android.view.ViewGroup;
import android.widget.TextView;
import android.widget.Toast;
import org.json.JSONArray;
import org.json.JSONObject;
import java.util.*;

/** Reuses the existing OEM summary control. The chooser is a themed Android
 * dialog, not a replacement for the OEM recording body or image renderer. */
final class NativeSummaryPicker {
    interface Source {
        String identity() throws Exception;
        HistoryImport.Entry resolve(String identity) throws Exception;
        boolean live(String identity);
    }
    private final Activity activity;
    private final ViewGroup root;
    private final View transcriptList;
    private final Source source;
    private final Handler main=new Handler(Looper.getMainLooper());
    private boolean busy,closed;
    private AlertDialog dialog;
    NativeSummaryPicker(Activity a,ViewGroup r,View list,Source s){
        activity=a;root=r;transcriptList=list;source=s;
    }
    private static boolean label(TextView v){
        CharSequence text=v.getText();
        return text!=null&&("智能整理".contentEquals(text)||"智能总结".contentEquals(text));
    }
    private void find(View v,List<TextView> out){
        if(v==transcriptList||v.getVisibility()!=View.VISIBLE)return;
        if(v instanceof TextView&&label((TextView)v))out.add((TextView)v);
        if(v instanceof ViewGroup){
            ViewGroup g=(ViewGroup)v;
            for(int i=0;i<g.getChildCount();i++)find(g.getChildAt(i),out);
        }
    }
    private static boolean singleControl(View v,TextView expected){
        if(v instanceof TextView)return v==expected||((TextView)v).getText().length()==0;
        if(v instanceof ViewGroup){
            ViewGroup g=(ViewGroup)v;
            for(int i=0;i<g.getChildCount();i++){
                View child=g.getChildAt(i);
                if(child.getVisibility()==View.VISIBLE&&!singleControl(child,expected))return false;
            }
        }
        return true;
    }
    void bind(){
        if(closed)return;
        List<TextView> labels=new ArrayList<>();find(root,labels);
        // Only intercept an unambiguous existing OEM control. Never make a
        // transcript paragraph clickable just because it contains the label.
        if(labels.size()!=1)return;
        TextView text=labels.get(0);
        View target=text;
        for(int depth=0;depth<4&&target!=root;depth++){
            if(target.isClickable()&&singleControl(target,text)){
                text.setText("智能总结");text.setEnabled(true);
                target.setEnabled(true);target.setOnClickListener(v->open());return;
            }
            if(!(target.getParent() instanceof View))break;
            target=(View)target.getParent();
        }
    }
    void close(){
        closed=true;
        if(dialog!=null){dialog.dismiss();dialog=null;}
    }
    private boolean live(String id){
        return !closed&&!activity.isDestroyed()&&!activity.isFinishing()&&source.live(id);
    }
    private void toast(String text){Toast.makeText(activity,text,Toast.LENGTH_SHORT).show();}
    private void open(){
        if(closed||busy)return;
        final String id;
        try{id=source.identity();if(id==null||!live(id)){toast("当前录音尚未准备好");return;}}
        catch(Exception e){toast("当前录音尚未准备好");return;}
        busy=true;
        Thread worker=new Thread(()->{
            try{
                if(!PowerPolicy.allowed())throw new java.io.IOException("Power priority");
                HistoryImport.Entry e=source.resolve(id);
                if(e==null)throw new java.io.IOException("Recording not found");
                JSONObject current=NativeCloudContent.request("list",e,null,0);
                JSONArray items=NativeCloudContent.request("templates",null,null,0).getJSONArray("items");
                List<String> ids=new ArrayList<>(),names=new ArrayList<>();
                String chosen=current.optString("template");
                int selected=-1;
                for(int i=0;i<items.length();i++){
                    JSONObject item=items.getJSONObject(i);String key=item.getString("id"),name=item.getString("name");
                    if(ids.contains(key)||name.trim().isEmpty())continue;
                    if(key.equals(chosen)){selected=ids.size();name+=" · 当前";}
                    ids.add(key);names.add(name);
                }
                if(ids.isEmpty())throw new java.io.IOException("No templates");
                final int initial=selected;
                main.post(()->{
                    busy=false;
                    if(!live(id))return;
                    show(id,e,ids,names,initial);
                });
            }catch(Exception e){main.post(()->{busy=false;if(live(id))toast("暂无法获取总结模板，请检查同步与网络状态");});}
        },"SogouSummaryTemplates");
        worker.setPriority(Thread.MIN_PRIORITY);worker.start();
    }
    private void show(String id,HistoryImport.Entry entry,List<String> ids,List<String> names,int selected){
        final int[] choice={selected};
        dialog=new AlertDialog.Builder(activity).setTitle("切换总结模板")
            .setSingleChoiceItems(names.toArray(new String[0]),selected,(d,n)->choice[0]=n)
            .setNegativeButton("取消",null)
            .setPositiveButton("切换模板",(d,w)->{
                int n=choice[0];if(n>=0&&n<ids.size())submit(id,entry,ids.get(n),false);
            })
            .setNeutralButton("重新总结",(d,w)->{
                int n=choice[0];if(n<0||n>=ids.size()||!live(id))return;
                String template=ids.get(n);
                dialog=new AlertDialog.Builder(activity).setTitle("重新生成总结？")
                    .setMessage("将重新生成所选模板的总结，可能产生 AI 服务费用。")
                    .setNegativeButton("取消",null)
                    .setPositiveButton("重新总结",(dd,ww)->submit(id,entry,template,true)).show();
            }).show();
    }
    private void submit(String id,HistoryImport.Entry entry,String template,boolean regenerate){
        if(busy||!live(id))return;
        busy=true;
        Thread worker=new Thread(()->{
            try{
                if(!PowerPolicy.allowed())throw new java.io.IOException("Power priority");
                HistoryImport.Entry now=source.resolve(id);
                if(now==null||!CloudSpool.recordId(entry).equals(CloudSpool.recordId(now)))throw new java.io.IOException("Recording changed");
                long generation=0;
                if(regenerate)generation=NativeCloudContent.request("list",now,template,0).optLong("generation",0);
                JSONObject result=NativeCloudContent.request(regenerate?"regenerate":"select",now,template,generation);
                String state=result.optString("summary_state");
                main.post(()->{busy=false;if(live(id))toast("done".equals(state)?"已切换到智能总结":"已选择模板，云端处理状态："+status(state));});
            }catch(Exception e){main.post(()->{busy=false;if(live(id))toast("总结操作未完成，请检查云端转写及同步状态");});}
        },"SogouSummarySelect");
        worker.setPriority(Thread.MIN_PRIORITY);worker.start();
    }
    private static String status(String s){
        switch(s){
            case "queued":return "排队中";
            case "running":return "整理中";
            case "retry":return "等待重试";
            case "blocked":return "处理受阻";
            default:return "待处理";
        }
    }
}
