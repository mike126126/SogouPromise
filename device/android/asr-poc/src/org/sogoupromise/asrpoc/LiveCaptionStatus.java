package org.sogoupromise.asrpoc;

/** Pure UI policy, independent of network availability. */
final class LiveCaptionStatus {
    static String label(int state,boolean eligible,boolean oem,boolean shown,
                        boolean failed,boolean power,boolean started,boolean released){
        if(oem)return null;
        if(state==2)return "本地中文转写准备就绪";
        if(state==3)return eligible?"已暂停":null;
        if(state!=1||!eligible)return null;
        if(failed||!power||released)return "本地转写暂不可用";
        if(shown)return null;
        return started?"正在聆听…":"正在启动本地转写…";
    }
    private LiveCaptionStatus(){}
}
