package org.sogoupromise.asrpoc;

import android.app.*;
import android.content.*;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.os.*;
import android.text.InputType;
import android.view.*;
import android.widget.*;
import de.robv.android.xposed.*;
import org.json.*;
import java.io.*;
import java.lang.reflect.*;
import java.util.*;

/** Replace only the obsolete OEM MultiClientsSyncHelpFragment content. */
final class NativePairUi {
    private static final String CLASS="com.sogou.iot.b1pro.launcher.ui.setting.MultiClientsSyncHelpFragment";
    private static final Map<Object,Page> pages=new WeakHashMap<>();
    private static final Handler MAIN=new Handler(Looper.getMainLooper());
    static void install(ClassLoader cl)throws Exception{
        Class<?> f=Class.forName(CLASS,false,cl);
        Method created=f.getDeclaredMethod("onViewCreated",View.class,Bundle.class);
        Method destroyed=f.getDeclaredMethod("onDestroyView");
        Method activity=f.getMethod("getActivity");
        XposedBridge.hookMethod(created,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                try{
                    View root=(View)p.args[0];
                    Activity a=(Activity)activity.invoke(p.thisObject);
                    if(a==null||!a.getPackageName().equals("com.sogou.iot.dolphin.launcher"))return;
                    if(!(root instanceof ScrollView))throw new IOException("Unexpected root: "+root.getClass().getName());
                    ScrollView scroll=(ScrollView)root;
                    if(scroll.getChildCount()!=1||!(scroll.getChildAt(0) instanceof LinearLayout))throw new IOException("Unexpected scroll content");
                    LinearLayout old=(LinearLayout)scroll.getChildAt(0);
                    // Verified against E2 APK fragment_multi_client_sync_help.xml:
                    // one ImageView followed by seven TextViews.
                    if(old.getChildCount()!=8||!(old.getChildAt(0) instanceof ImageView))throw new IOException("Unexpected help layout child count: "+old.getChildCount());
                    for(int i=1;i<8;i++)if(!(old.getChildAt(i) instanceof TextView))throw new IOException("Unexpected help text at "+i);
                    log("v0.18.1 verified original help layout: 1 image + 7 text views");
                    Page previous=pages.remove(p.thisObject);if(previous!=null)previous.close();
                    Page page=new Page(a,scroll);
                    ViewGroup.LayoutParams lp=old.getLayoutParams();
                    scroll.removeView(old);
                    try{scroll.addView(page.content,lp);}catch(Throwable error){scroll.addView(old,lp);throw error;}
                    pages.put(p.thisObject,page);
                    page.start();
                }catch(Throwable e){log("v0.18.1 pair page refused: "+e.getClass().getSimpleName()+": "+e.getMessage());}
            }
        });
        XposedBridge.hookMethod(destroyed,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                Page page=pages.remove(p.thisObject);if(page!=null)page.close();
            }
        });
        log("v0.18.1 native multi-client sync page hook installed");
    }
    private static void log(String s){
        try{XposedBridge.class.getMethod("log",String.class).invoke(null,"SogouASRProbe "+s);}catch(Exception ignored){}
    }
    private static final class Page {
        final Activity a;final ScrollView root;final LinearLayout content;
        final EditText origin;final TextView status,info;final Button pair,verify,cancel,unbind;final ImageView qr;
        boolean closed,busy,initial=true,qrReady,ownAttempt;String lastPng="",phase="";
        final Runnable refresh=()->poll();
        Page(Activity activity,ScrollView scroll){
            a=activity;root=scroll;
            content=new LinearLayout(a);content.setOrientation(LinearLayout.VERTICAL);
            int pad=dp(14);content.setPadding(pad,pad,pad,pad);
            TextView title=text("搜狗之约 · 多端同步",20);title.setGravity(Gravity.CENTER);content.addView(title);
            info=text("配置自己的 HTTPS 服务器，使用搜狗之约 APP 扫码。",14);content.addView(info);
            origin=new EditText(a);origin.setSingleLine(true);origin.setTextSize(14);
            origin.setTextColor(0xffeeeeee);origin.setHintTextColor(0xffaaaaaa);
            origin.setInputType(InputType.TYPE_CLASS_TEXT|InputType.TYPE_TEXT_VARIATION_URI);
            origin.setHint("https://你的服务器域名");content.addView(origin,new LinearLayout.LayoutParams(-1,-2));
            status=text("正在读取后台服务",14);content.addView(status);
            qr=new ImageView(a);qr.setScaleType(ImageView.ScaleType.FIT_CENTER);
            qr.setBackgroundColor(0xffffffff);qr.setVisibility(View.GONE);
            // Fit the available physical width; preserve the QR quiet zone.
            int size=Math.min(dp(250),Math.max(dp(120),a.getResources().getDisplayMetrics().widthPixels-2*pad));
            LinearLayout.LayoutParams qlp=new LinearLayout.LayoutParams(size,size);qlp.gravity=Gravity.CENTER_HORIZONTAL;
            content.addView(qr,qlp);
            pair=button("生成绑定二维码");verify=button("刷新连接状态");cancel=button("取消扫码");unbind=button("解除绑定");
            pair.setOnClickListener(v->begin());verify.setOnClickListener(v->call("pair_verify",null,false));
            cancel.setOnClickListener(v->call("pair_cancel",null,false));
            unbind.setOnClickListener(v->new AlertDialog.Builder(a).setTitle("解除绑定？")
                .setMessage("仅解除本机与服务端的绑定，不删除录音。")
                .setNegativeButton("取消",null).setPositiveButton("解除绑定",(d,w)->call("pair_unbind",null,true)).show());
            cancel.setVisibility(View.GONE);unbind.setVisibility(View.GONE);
            TextView footer=text("本测试版只验证绑定与连接，不上传录音，不调用云端 AI。",12);content.addView(footer);
            content.setFocusableInTouchMode(true);content.requestFocus();
        }
        int dp(int n){return (int)(n*a.getResources().getDisplayMetrics().density+0.5f);}
        TextView text(String s,int size){TextView t=new TextView(a);t.setText(s);t.setTextColor(0xffeeeeee);t.setTextSize(size);t.setPadding(0,dp(6),0,dp(6));return t;}
        Button button(String s){Button b=new Button(a);b.setAllCaps(false);b.setText(s);b.setTextSize(14);content.addView(b,new LinearLayout.LayoutParams(-1,-2));return b;}
        void start(){marker("pair-v181-page.txt","opened");log("v0.18.1 native pairing page attached");call("pair_verify",null,false);}
        boolean live(){return !closed&&!a.isFinishing()&&!a.isDestroyed()&&root.isAttachedToWindow()&&root.isShown();}
        void close(){
            closed=true;MAIN.removeCallbacks(refresh);qr.setImageDrawable(null);lastPng="";
            if(ownAttempt&&!busy)cancelLater();
        }
        void cancelLater(){
            Thread t=new Thread(()->{try{AgentProbe.request(new JSONObject().put("op","pair_cancel"));}catch(Exception ignored){}},"SogouPairClose");
            t.setPriority(Thread.MIN_PRIORITY);t.start();
        }
        void poll(){
            if(closed)return;
            if(live()&&!busy){
                PowerManager pm=(PowerManager)a.getSystemService(Context.POWER_SERVICE);
                if(pm!=null&&pm.isInteractive())call("pair_status",null,false);
            }
            MAIN.removeCallbacks(refresh);MAIN.postDelayed(refresh,2000);
        }
        void begin(){
            if(busy||closed)return;
            String address=origin.getText().toString().trim();
            if(!address.startsWith("https://")){status.setText("请输入完整 HTTPS 服务器地址");return;}
            try{((android.view.inputmethod.InputMethodManager)a.getSystemService(Context.INPUT_METHOD_SERVICE)).hideSoftInputFromWindow(origin.getWindowToken(),0);}catch(Exception ignored){}
            ownAttempt=true;call("pair_start",address,false);
        }
        void call(String op,String address,boolean confirmed){
            if(closed||busy)return;
            busy=true;
            if(!"pair_status".equals(op)){status.setText("正在处理…");pair.setEnabled(false);verify.setEnabled(false);}
            Thread t=new Thread(()->{
                JSONObject reply=null;String failure=null;
                try{
                    if(address!=null)AgentProbe.request(new JSONObject().put("op","pair_config").put("origin",address));
                    reply=AgentProbe.request(new JSONObject().put("op",op).put("confirm",confirmed)).getJSONObject("pair");
                }catch(Exception e){failure=e.getMessage();}
                final JSONObject value=reply;final String error=failure;
                MAIN.post(()->{
                    busy=false;
                    if(closed){if(ownAttempt)cancelLater();return;}
                    if(value!=null)render(value);
                    else{status.setText("后台连接失败："+(error==null?"请重试":error));pair.setEnabled(true);verify.setEnabled(true);}
                    MAIN.removeCallbacks(refresh);MAIN.postDelayed(refresh,2000);
                });
            },"SogouPairUI");t.setPriority(Thread.MIN_PRIORITY);t.start();
        }
        void render(JSONObject v){
            boolean bound=v.optBoolean("bound"),online=v.optBoolean("online");phase=v.optString("state");
            boolean pending=phase.equals("recovering")||phase.equals("binding");
            boolean running=phase.equals("starting")||phase.equals("ready")||phase.equals("checking")||phase.equals("cancelling")||phase.equals("unbinding")||phase.equals("binding");
            if(initial){origin.setText(v.optString("server_origin"));initial=false;}
            origin.setEnabled(!bound&&!pending&&!running);
            pair.setEnabled(!bound&&!pending&&!running);
            verify.setEnabled(!running);
            cancel.setVisibility(phase.equals("starting")||phase.equals("ready")?View.VISIBLE:View.GONE);
            unbind.setVisibility(bound?View.VISIBLE:View.GONE);unbind.setEnabled(!running);
            String text=bound?(online?"已绑定 · 在线":"已绑定 · 暂未确认在线"):pending?"正在确认绑定":phase.equals("ready")?"请使用 APP 扫码":running?"连接中":"尚未绑定";
            status.setText(text+"\n"+v.optString("message",""));
            String png=v.optString("qr_png","");
            if(phase.equals("ready")&&v.optLong("expires")>System.currentTimeMillis()/1000L&&!png.isEmpty()&&png.length()<=60000){
                try{
                    if(!png.equals(lastPng)){
                        byte[] bytes=android.util.Base64.decode(png,android.util.Base64.DEFAULT);
                        Bitmap bitmap=BitmapFactory.decodeByteArray(bytes,0,bytes.length);
                        if(bitmap==null||bitmap.getWidth()!=288||bitmap.getHeight()!=288)throw new IOException("Invalid QR bitmap");
                        qr.setImageBitmap(bitmap);lastPng=png;
                    }
                    qr.setVisibility(View.VISIBLE);
                    if(!qrReady){qrReady=true;marker("pair-v181-qr.txt","ready");}
                }catch(Exception e){qr.setVisibility(View.GONE);lastPng="";}
            }else{qr.setVisibility(View.GONE);qr.setImageDrawable(null);lastPng="";qrReady=false;}
            if(bound&&online){ownAttempt=false;marker("pair-v181-bound.txt","verified "+v.optString("device_id"));}
        }
        void marker(String name,String value){
            File f=new File(a.getFilesDir(),"sogoupromise-asr-poc/"+name);
            if(f.exists())return;
            try(FileOutputStream out=new FileOutputStream(f)){out.write((value+" pid="+android.os.Process.myPid()+"\n").getBytes("UTF-8"));}
            catch(IOException ignored){}
        }
    }
}
