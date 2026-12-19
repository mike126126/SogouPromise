package org.sogoupromise.asrpoc;

import android.app.Activity;
import android.graphics.Color;
import android.os.*;
import android.text.TextUtils;
import android.view.*;
import android.widget.*;
import org.json.JSONObject;
import java.lang.reflect.Constructor;
import java.util.*;

/** Two mutually exclusive content panels. The OEM RecyclerView and its
 * original adapter remain untouched for the raw transcript and pictures.
 * No overlay is created for the transcript. */
final class NativeRecordTabs {
    private final Activity activity;
    private final ViewGroup root;
    private final View bar,list;
    private final Handler handler=new Handler(Looper.getMainLooper());
    private LinearLayout tabs;
    private ScrollView summary;
    private TextView summaryText,summaryTab,rawTab,header;
    private CharSequence originalHeader;
    private String appliedHeader;
    private int headerLines;
    private android.text.TextUtils.TruncateAt headerEllipsize;
    private String identity;
    private HistoryImport.Entry entry;
    private JSONObject result;
    private Map<Integer,NativeSummaryImages.Thumb> thumbnails=Collections.emptyMap();
    private String lastRender;
    private boolean reading,closed,raw;
    private long refreshAt;
    private int barVisibility,listVisibility;
    NativeRecordTabs(Activity a,ViewGroup root,View bar,View list){
        this.activity=a;this.root=root;this.bar=bar;this.list=list;
    }
    private static ViewGroup.LayoutParams copy(View v)throws Exception{
        ViewGroup.LayoutParams lp=v.getLayoutParams();
        if(lp==null||!lp.getClass().getName().equals("androidx.constraintlayout.widget.ConstraintLayout$LayoutParams"))
            throw new IllegalArgumentException("Unexpected detail constraints");
        Constructor<?> c=lp.getClass().getConstructor(lp.getClass());
        return (ViewGroup.LayoutParams)c.newInstance(lp);
    }
    void bind(HistoryImport.Entry e,boolean nativeRawReady){
        if(closed||e==null||!nativeRawReady||!root.isShown())return;
        String key=e.id+"\n"+e.path+"\n"+e.size+"\n"+e.mtime;
        if(identity!=null&&!identity.equals(key))reset();
        identity=key;entry=e;
        if(tabs==null&&!attach())return;
        if(!reading&&SystemClock.elapsedRealtime()>=refreshAt)refresh();
        apply();
    }
    private boolean attach(){
        // Verify the two original native siblings, and copy their OEM
        // constraints. Only one child of each pair is visible at a time;
        // the raw panel is the actual OEM list, not duplicated text.
        if(bar.getParent()!=root||list.getParent()!=root||
            bar.getVisibility()!=View.VISIBLE||list.getVisibility()!=View.VISIBLE)return false;
        try{
            ViewGroup.LayoutParams tabParams=copy(bar),summaryParams=copy(list);
            barVisibility=bar.getVisibility();listVisibility=list.getVisibility();
            LinearLayout row=new LinearLayout(activity);row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.CENTER_VERTICAL);row.setId(View.generateViewId());
            TextView s=tab("智能总结"),r=tab("逐字稿原文");
            row.addView(s,new LinearLayout.LayoutParams(0,-1,1));
            row.addView(r,new LinearLayout.LayoutParams(0,-1,1));
            ScrollView panel=new ScrollView(activity);panel.setId(View.generateViewId());
            panel.setFillViewport(true);panel.setVisibility(View.INVISIBLE);
            TextView text=new TextView(activity);
            text.setTextColor(Color.rgb(240,240,240));text.setTextSize(17);
            int p=(int)(12*activity.getResources().getDisplayMetrics().density+.5f);
            text.setPadding(p,p,p,p);text.setTextIsSelectable(true);
            panel.addView(text,new ScrollView.LayoutParams(-1,-2));
            // Copy layout before modifying visibility. Original nodes are
            // INVISIBLE, not GONE, so dependent constraints retain geometry.
            tabs=row;summary=panel;summaryText=text;summaryTab=s;rawTab=r;
            root.addView(row,tabParams);root.addView(panel,summaryParams);
            s.setOnClickListener(v->{raw=false;apply();});
            r.setOnClickListener(v->{raw=true;apply();});
            raw=false;apply();return true;
        }catch(Throwable e){reset();return false;}
    }
    private TextView tab(String label){
        TextView v=new TextView(activity);v.setGravity(Gravity.CENTER);
        v.setText(label);v.setTextSize(16);v.setClickable(true);
        return v;
    }
    boolean attached(){return tabs!=null;}
    private void collectHeader(View v,List<TextView> out){
        if(v.getVisibility()!=View.VISIBLE)return;
        if(v instanceof TextView){TextView t=(TextView)v;String label=t.getText().toString().replaceAll("\\s+","");if(label.matches("[0-9]{1,3}h[0-9]{1,2}m[0-9]{1,2}s")||label.matches("[0-9]{1,3}:[0-9]{2}:[0-9]{2}"))out.add(t);}
        if(v instanceof ViewGroup){ViewGroup g=(ViewGroup)v;for(int i=0;i<g.getChildCount();i++)collectHeader(g.getChildAt(i),out);}
    }
    private void updateHeader(){
        if(entry==null)return;
        if(header==null){View top=root.findViewById(0x7f0a0377);if(top==null||top==root)return;List<TextView> candidates=new ArrayList<>();collectHeader(top,candidates);if(candidates.size()!=1)return;header=candidates.get(0);originalHeader=header.getText();headerLines=header.getMaxLines();headerEllipsize=header.getEllipsize();}
        if(appliedHeader!=null&&!appliedHeader.contentEquals(header.getText()))originalHeader=header.getText();
        String name=result==null?entry.title:result.optString("title",entry.title);if(name==null||name.trim().isEmpty())return;
        header.setMaxLines(1);header.setEllipsize(android.text.TextUtils.TruncateAt.END);header.setText(name);appliedHeader=name;
    }
    private void apply(){
        if(tabs==null||summary==null)return;
        updateHeader();
        bar.setVisibility(View.INVISIBLE);
        list.setVisibility(raw?View.VISIBLE:View.INVISIBLE);
        summary.setVisibility(raw?View.INVISIBLE:View.VISIBLE);
        summaryTab.setSelected(!raw);rawTab.setSelected(raw);
        summaryTab.setTextColor(raw?0xffc9c9c9:0xffff783d);
        rawTab.setTextColor(raw?0xffff783d:0xffc9c9c9);
        String value="尚未生成智能总结";
        if(result!=null){
            String status=result.optString("summary_state");
            if("done".equals(status))value=result.optString("summary");
            else if("queued".equals(status)||"running".equals(status)||"retry".equals(status))value="正在生成智能总结…";
            else if("blocked".equals(status))value="智能总结暂不可用，请检查云端服务";
        }else if(reading)value="正在读取智能总结…";
        else value="尚未取得云端智能总结";
        String renderKey=value+"\n"+(result==null?"":String.valueOf(result.optJSONObject("recording_fusion"))+String.valueOf(result.optJSONArray("recording_image_pages"))+String.valueOf(result.optJSONArray("recording_image_offsets_ms")))+thumbnails.entrySet().stream().map(x->x.getKey()+":"+x.getValue().key).sorted().reduce("",(a,b)->a+"\n"+b);
        if(!renderKey.equals(lastRender)){
            summaryText.setText(NativeSummaryImages.render(activity,value,result,entry==null?0:entry.duration,thumbnails));
            lastRender=renderKey;
        }
    }
    private void refresh(){
        if(reading||entry==null||identity==null)return;
        final HistoryImport.Entry e=entry;final String key=identity;
        final Map<Integer,NativeSummaryImages.Thumb> cache=new HashMap<>(thumbnails);
        reading=true;refreshAt=SystemClock.elapsedRealtime()+10000;
        Thread t=new Thread(()->{
            JSONObject v=null;Map<Integer,NativeSummaryImages.Thumb> photos=Collections.emptyMap();
            try{if(PowerPolicy.allowed()){v=NativeCloudContent.request("detail",e,null,0);photos=NativeSummaryImages.load(v,e,cache);}}
            catch(Exception ignored){}
            final JSONObject answer=v;final Map<Integer,NativeSummaryImages.Thumb> loaded=photos;
            handler.post(()->{
                reading=false;
                if(closed||!key.equals(identity)||!root.isAttachedToWindow())return;
                // No stale cloud result after server binding becomes invalid.
                result=answer;thumbnails=loaded;
                apply();
            });
        },"SogouRecordSummaryTab");
        t.setPriority(Thread.MIN_PRIORITY);t.start();
    }
    void reset(){
        if(tabs!=null){root.removeView(tabs);bar.setVisibility(barVisibility);}
        if(summary!=null){root.removeView(summary);list.setVisibility(listVisibility);}
        if(header!=null){if(appliedHeader!=null&&appliedHeader.contentEquals(header.getText()))header.setText(originalHeader);if(headerLines>=0)header.setMaxLines(headerLines);header.setEllipsize(headerEllipsize);}
        header=null;appliedHeader=null;
        tabs=null;summary=null;summaryText=null;summaryTab=null;rawTab=null;
        identity=null;entry=null;result=null;thumbnails=Collections.emptyMap();lastRender=null;refreshAt=0;raw=false;
    }
    void close(){closed=true;handler.removeCallbacksAndMessages(null);reset();}
}
