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

/** Reuse the original OEM illustration and text styles with SogouPromise copy. */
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
                    log("v0.18.3 verified original help layout: 1 image + 7 text views");
                    Page previous=pages.remove(p.thisObject);if(previous!=null)previous.close();
                    // Preserve the real image, text widgets and their OEM styles;
                    // replace obsolete service copy rather than append a second guide.
                    Page page=new Page(a,scroll,old);
                    page.attach(old);
                    pages.put(p.thisObject,page);
                    page.start();
                }catch(Throwable e){log("v0.18.3 pair page refused: "+e.getClass().getSimpleName()+": "+e.getMessage());}
            }
        });
        XposedBridge.hookMethod(destroyed,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                Page page=pages.remove(p.thisObject);if(page!=null)page.close();
            }
        });
        log("v0.18.3 native multi-client sync page hook installed");
    }
    private static void log(String s){
        try{XposedBridge.class.getMethod("log",String.class).invoke(null,"SogouASRProbe "+s);}catch(Exception ignored){}
    }
    private static final class Page {
        final Activity a;final ScrollView root;final LinearLayout content;
        final EditText origin;final TextView status;final Button pair,verify,cancel,unbind,migrate,retry;final ImageView qr;
        final TextView intro,heading,steps,serverHeading;final LinearLayout.LayoutParams statusParams;
        final Set<String> markers=new HashSet<>();boolean pollNeeded;
        boolean closed,busy,initial=true,qrReady,ownAttempt;String lastPng="",phase="";
        final Runnable refresh=()->poll();
        Page(Activity activity,ScrollView scroll,LinearLayout original)throws Exception{
            a=activity;root=scroll;
            content=new LinearLayout(a);content.setOrientation(LinearLayout.VERTICAL);
            // OEM resource order: image, paragraph (cd), heading (ce),
            // paragraph (cd), heading (ce), paragraph (cd), heading (ce), paragraph (cd).
            intro=(TextView)original.getChildAt(1);heading=(TextView)original.getChildAt(2);
            steps=(TextView)original.getChildAt(3);serverHeading=(TextView)original.getChildAt(4);
            status=(TextView)original.getChildAt(5);
            TextView originalBody=intro;
            LinearLayout.LayoutParams bodyParams=new LinearLayout.LayoutParams((LinearLayout.LayoutParams)originalBody.getLayoutParams());
            statusParams=new LinearLayout.LayoutParams((LinearLayout.LayoutParams)status.getLayoutParams());
            // The actual original Wi-Fi password field, inflated without the fragment
            // or its listeners. Change only its input purpose and hint.
            View inputLayout=inflate("fragment_wifi_pwd");
            View input=inputLayout.findViewById(0x7f0a022f);
            if(!(input instanceof EditText))throw new IOException("OEM input component not found");
            origin=(EditText)input;((ViewGroup)origin.getParent()).removeView(origin);origin.setId(View.generateViewId());
            origin.setSingleLine(true);origin.setInputType(InputType.TYPE_CLASS_TEXT|InputType.TYPE_TEXT_VARIATION_URI);
            origin.setTypeface(originalBody.getTypeface());origin.setHint("https://你的服务器域名");
            LinearLayout.LayoutParams fieldParams=new LinearLayout.LayoutParams(-1,-2);
            fieldParams.setMargins(bodyParams.leftMargin,dp(8),bodyParams.rightMargin,dp(8));
            content.addView(origin,fieldParams);
            int pad=Math.max(bodyParams.leftMargin,bodyParams.rightMargin);
            qr=new ImageView(a);qr.setScaleType(ImageView.ScaleType.FIT_CENTER);
            qr.setBackgroundColor(0xffffffff);qr.setVisibility(View.GONE);
            // Fit the available physical width; preserve the QR quiet zone.
            int size=Math.min(dp(250),Math.max(dp(120),a.getResources().getDisplayMetrics().widthPixels-2*pad));
            LinearLayout.LayoutParams qlp=new LinearLayout.LayoutParams(size,size);qlp.gravity=Gravity.CENTER_HORIZONTAL;
            content.addView(qr,qlp);
            View guide=inflate("fragment_guide"),guide2=inflate("fragment_guide");
            pair=button(guide,"生成二维码",true,bodyParams);verify=button(guide,"刷新",false,bodyParams);cancel=button(guide2,"取消扫码",false,bodyParams);unbind=button(guide2,"解除绑定",true,bodyParams);
            pair.setOnClickListener(v->begin());verify.setOnClickListener(v->call("pair_verify",null,false));
            cancel.setOnClickListener(v->call("pair_cancel",null,false));
            unbind.setText("更换服务器");
            unbind.setOnClickListener(v->new AlertDialog.Builder(a).setTitle("更换服务器？")
                .setMessage("连接全新的服务实例，需要解除旧绑定并重新扫码。原录音不会删除。若只是更换域名或搬迁同一服务，请选择迁移服务器。")
                .setNegativeButton("取消",null).setPositiveButton("更换服务器",(d,w)->call("pair_unbind",null,true)).show());
            migrate=button(inflate("fragment_guide"),"迁移服务器",true,bodyParams);
            migrate.setOnClickListener(v->migrationDialog());migrate.setVisibility(View.GONE);
            retry=button(inflate("fragment_guide"),"重试同步",false,bodyParams);
            retry.setOnClickListener(v->retrySync());retry.setVisibility(View.GONE);
            cancel.setVisibility(View.GONE);unbind.setVisibility(View.GONE);
            content.setFocusableInTouchMode(true);
        }
        void attach(LinearLayout original){
            intro.setText("搜狗之约将录音笔连接到你自己的服务器。绑定后，可使用搜狗之约 APP；录音同步功能正在开发中。");
            heading.setText("搜狗之约 APP");
            steps.setText("在浏览器中打开你的搜狗之约服务器，登录 APP 后进入设备管理，扫描录音笔上的二维码完成绑定。");
            serverHeading.setText("服务器设置");
            for(int i=original.getChildCount()-1;i>=5;i--)original.removeViewAt(i);
            status.setText("正在读取连接状态");
            content.addView(status,1,statusParams);
            original.addView(content,new LinearLayout.LayoutParams(-1,-2));
            // Do not force focus or open the keyboard on entering a bound page.
        }
        int dp(int n){return (int)(n*a.getResources().getDisplayMetrics().density+0.5f);}
        View inflate(String name)throws IOException{
            int id=a.getResources().getIdentifier(name,"layout",a.getPackageName());
            if(id==0)throw new IOException("OEM layout missing: "+name);
            return LayoutInflater.from(a).inflate(id,null,false);
        }
        Button button(View sample,String label,boolean primary,LinearLayout.LayoutParams body)throws Exception{
            // These are the actual primary and secondary buttons from fragment_guide.xml,
            // including OEM style 0x7f1300e5 and backgrounds 0x7f0800b4/0x7f0800b6.
            View view=sample.findViewById(primary?0x7f0a0104:0x7f0a00fc);
            if(!(view instanceof Button))throw new IOException("OEM guide button missing");
            Button b=(Button)view;ViewGroup.LayoutParams nativeParams=b.getLayoutParams();
            ((ViewGroup)b.getParent()).removeView(b);b.setId(View.generateViewId());
            b.setText(label);
            LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(nativeParams.width>0?nativeParams.width:-1,nativeParams.height==0?-2:nativeParams.height);
            lp.gravity=Gravity.CENTER_HORIZONTAL;lp.setMargins(body.leftMargin,dp(8),body.rightMargin,dp(8));
            content.addView(b,lp);return b;
        }
        void start(){marker("pair-v183-page.txt","opened native_image native_text_styles native_guide_buttons");log("v0.18.3 native pairing page attached");call("pair_status",null,false);}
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
            if(live()&&!busy&&pollNeeded){
                PowerManager pm=(PowerManager)a.getSystemService(Context.POWER_SERVICE);
                if(pm!=null&&pm.isInteractive())call("pair_status",null,false);
            }
            MAIN.removeCallbacks(refresh);if(pollNeeded)MAIN.postDelayed(refresh,2000);
        }
        void begin(){
            if(busy||closed)return;
            String address=origin.getText().toString().trim();
            if(!address.startsWith("https://")){status.setText("请输入完整 HTTPS 服务器地址");return;}
            try{((android.view.inputmethod.InputMethodManager)a.getSystemService(Context.INPUT_METHOD_SERVICE)).hideSoftInputFromWindow(origin.getWindowToken(),0);}catch(Exception ignored){}
            ownAttempt=true;call("pair_start",address,false);
        }
        void migrationDialog(){
            if(busy||closed)return;
            EditText input=new EditText(a);input.setSingleLine(true);
            input.setInputType(InputType.TYPE_CLASS_TEXT|InputType.TYPE_TEXT_VARIATION_URI);
            input.setText(origin.getText());input.selectAll();
            new AlertDialog.Builder(a).setTitle("迁移服务器")
                .setMessage("只更改 HTTPS 地址，保留绑定、已同步录音和未完成任务。请先停止原服务并完整迁移数据。")
                .setView(input).setNegativeButton("取消",null)
                .setPositiveButton("验证并迁移",(d,w)->{
                    String value=input.getText().toString().trim();
                    if(!value.startsWith("https://")){status.setText("请输入完整 HTTPS 地址");return;}
                    call("pair_migrate",value,true);
                }).show();
        }
        void retrySync(){
            if(closed||busy)return;busy=true;retry.setEnabled(false);
            Thread t=new Thread(()->{
                String result;
                try{
                    JSONObject s=AgentProbe.request(new JSONObject().put("op","sync_auto_retry")).getJSONObject("sync");
                    if(!"retry_requested".equals(s.optString("phase")))throw new IOException("Retry not accepted");
                    result="已请求重试，录音笔空闲时继续同步";
                }catch(Exception e){result="未能请求重试："+e.getMessage();}
                final String text=result;
                MAIN.post(()->{busy=false;if(!closed){status.setText(text);retry.setEnabled(true);}});
            },"SogouRetrySync");t.setPriority(Thread.MIN_PRIORITY);t.start();
        }
        void call(String op,String address,boolean confirmed){
            if(closed||busy)return;
            busy=true;
            if(!"pair_status".equals(op)){status.setText("正在处理…");pair.setEnabled(false);verify.setEnabled(false);}
            Thread t=new Thread(()->{
                JSONObject reply=null;String failure=null;
                try{
                    if(address!=null&&!"pair_migrate".equals(op))AgentProbe.request(new JSONObject().put("op","pair_config").put("origin",address));
                    JSONObject request=new JSONObject().put("op",op).put("confirm",confirmed);
                    if("pair_migrate".equals(op))request.put("origin",address);
                    reply=AgentProbe.request(request).getJSONObject("pair");
                }catch(Exception e){failure=e.getMessage();}
                final JSONObject value=reply;final String error=failure;
                MAIN.post(()->{
                    busy=false;
                    if(closed){if(ownAttempt)cancelLater();return;}
                    if(value!=null)render(value);
                    else{pollNeeded=false;status.setText("连接失败，请刷新重试"+(error==null?"":"\n"+error));pair.setEnabled(true);verify.setEnabled(true);migrate.setEnabled(true);}
                    MAIN.removeCallbacks(refresh);if(pollNeeded)MAIN.postDelayed(refresh,2000);
                });
            },"SogouPairUI");t.setPriority(Thread.MIN_PRIORITY);t.start();
        }
        void render(JSONObject v){
            boolean bound=v.optBoolean("bound"),online=v.optBoolean("online");phase=v.optString("state");
            boolean pending=phase.equals("recovering")||phase.equals("binding");
            boolean running=phase.equals("starting")||phase.equals("ready")||phase.equals("checking")||phase.equals("cancelling")||phase.equals("unbinding")||phase.equals("binding")||phase.equals("migrating");
            pollNeeded=running;
            if(initial||bound){origin.setText(v.optString("server_origin"));initial=false;}
            pair.setVisibility(bound?View.GONE:View.VISIBLE);
            origin.setEnabled(!bound&&!pending&&!running);
            pair.setEnabled(!bound&&!pending&&!running);
            verify.setEnabled(!running);
            cancel.setVisibility(phase.equals("starting")||phase.equals("ready")?View.VISIBLE:View.GONE);
            unbind.setVisibility(bound?View.VISIBLE:View.GONE);unbind.setEnabled(!running);
            migrate.setVisibility(bound?View.VISIBLE:View.GONE);migrate.setEnabled(!running&&!pending);
            retry.setVisibility(bound?View.VISIBLE:View.GONE);retry.setEnabled(!running&&!pending);
            String text=bound?(online?"已绑定 · 在线":"已绑定 · 暂未确认在线"):pending?"正在确认绑定":phase.equals("ready")?"请使用 APP 扫码":running?"连接中":"尚未绑定";
            // Keep the consumer-facing page concise; detailed model compatibility
            // diagnostics remain in Agent status, not in the original-style guide.
            String message=v.optString("message","");
            String display=phase.equals("migrating")?"正在验证迁移…":bound?text:phase.equals("ready")?"请使用搜狗之约 APP 扫码":text;
            if(bound&&!running&&(message.contains("迁移")||message.contains("认证未确认")))display+="\n"+message;
            if(!bound&&!running&&!message.isEmpty()&&!pending)display+="\n"+message;
            if(!display.contentEquals(status.getText()))status.setText(display);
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
                    if(!qrReady){qrReady=true;marker("pair-v183-qr.txt","ready");}
                }catch(Exception e){qr.setVisibility(View.GONE);lastPng="";}
            }else if(qr.getVisibility()!=View.GONE||!lastPng.isEmpty()){qr.setVisibility(View.GONE);qr.setImageDrawable(null);lastPng="";qrReady=false;}
            if(bound&&online){ownAttempt=false;marker("pair-v183-bound.txt","verified "+v.optString("device_id"));}
        }
        void marker(String name,String value){
            File f=new File(a.getFilesDir(),"sogoupromise-asr-poc/"+name);
            if(!markers.add(name))return;
            Thread t=new Thread(()->{
                try(FileOutputStream out=new FileOutputStream(f)){out.write((value+" pid="+android.os.Process.myPid()+"\n").getBytes("UTF-8"));}
                catch(IOException ignored){}
            },"SogouPairMarker");t.setPriority(Thread.MIN_PRIORITY);t.start();
        }
    }
}
