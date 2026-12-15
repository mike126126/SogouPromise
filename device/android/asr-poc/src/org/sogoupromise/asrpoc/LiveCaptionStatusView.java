package org.sogoupromise.asrpoc;

import android.app.Activity;
import android.view.View;
import android.widget.TextView;
import android.util.Log;
import java.lang.ref.WeakReference;

/**
 * Reuse the OEM hint label only for the exact two known ASR gate branches.
 * No listener replacement: hide the obsolete action while we own its label.
 * If the OEM changes mode/text, drop ownership without restoring stale UI.
 */
final class LiveCaptionStatusView {
    private WeakReference<TextView> owned=new WeakReference<>(null);
    private String replacement;
    private String original;
    private int buttonVisibility;
    private boolean logged;
    private static boolean matches(Activity a,CharSequence text,int id){
        try{return text!=null&&a.getResources().getResourceTypeName(id).equals("string")
            &&a.getText(id).toString().contentEquals(text);}catch(RuntimeException e){return false;}
    }
    void apply(Activity a,View root,String next){
        int hintId=a.getResources().getIdentifier("toast_btn_text","id",a.getPackageName());
        int btnId=a.getResources().getIdentifier("toast_btn","id",a.getPackageName());
        if(hintId==0||btnId==0)return;
        View raw=root.findViewById(hintId),button=root.findViewById(btnId);
        if(!(raw instanceof TextView)||button==null)return;
        TextView hint=(TextView)raw;
        CharSequence current=hint.getText();
        // VDEX MainFragment.showContentLay: offline 0x025b, stopped 0x02cd.
        boolean gate=matches(a,current,0x7f120608)||matches(a,current,0x7f120601);
        boolean ours=owned.get()==hint&&replacement!=null&&replacement.contentEquals(current);
        if(hint.getVisibility()!=View.VISIBLE){
            // The renderer or OEM has hidden the hint. Do not reveal it over captions.
            clear();return;
        }
        if(!gate&&!ours){clear();return;}
        if(next==null){
            if(ours){hint.setText(original);button.setVisibility(buttonVisibility);}
            clear();return;
        }
        if(gate){
            owned=new WeakReference<>(hint);original=current.toString();buttonVisibility=button.getVisibility();
        }
        replacement=next;
        if(!next.contentEquals(current))hint.setText(next);
        if(button.getVisibility()!=View.GONE)button.setVisibility(View.GONE);
        if(!logged){logged=true;Log.i("SogouLiveASR","LIVE_STATUS_HINT_ACTIVE=1");}
    }
    private void clear(){owned=new WeakReference<>(null);replacement=null;original=null;}
}
