import QtQuick 2.9
import com.sogou.Constant 1.0
import "NativeRoutes.js" as Routes

// Instantiated by the OEM home page shim. Native recording pages stay alive
// behind this visual layer and continue to own hardware key and file handling.
Item {
    id:host
    property var nativeStack
    property var mit
    property var music
    property var device
    property var globalState
    property var bluetooth
    property var meetingPage
    property int currentMode:globalState?globalState.sessionMode:0
    property int nativeState:2
    property bool savePending:false
    property bool pendingMark:false
    property double lastSample:0
    property int requestGeneration:0
    property bool requestPending:false
    property string liveText:""
    property string liveStatus:"等待录音"
    function moveHome(){desktop.back();desktop.page=1;desktop.subpage=""}
    function busy(){return nativeState!==2||savePending||(globalState&&(globalState.isRecording||globalState.isMemoRecording))}
    function label(){
        if(currentMode===Constant.MeetingMode)return "会议模式"
        if(currentMode===Constant.TrainingMode)return "听课模式"
        if(currentMode===Constant.InterviewMode)return "采访模式"
        if(currentMode===Constant.MusicMode)return "音乐模式"
        return ""
    }
    function duration(){
        var t=globalState?Math.max(0,Math.floor(globalState.recordTime)):0
        function pad(n){return n<10?"0"+n:""+n}
        return pad(Math.floor(t/3600))+":"+pad(Math.floor(t/60)%60)+":"+pad(t%60)
    }
    function acceptState(s){
        if(s!==0&&s!==1&&s!==2)return
        if(s===0&&nativeState===2){savePending=true;pendingMark=false;lastSample=0;liveText="";liveStatus="等待实时转写";requestGeneration++}
        if(s===2){pendingMark=false;desktop.level=0;desktop.dbText="— dB";desktop.angle=0;requestGeneration++;liveText="";liveStatus="等待录音"}
        nativeState=s
    }
    function sample(s){
        if(nativeState!==0||typeof s!=="number"||!isFinite(s))return
        var v=Math.max(0,Math.min(1,s*(currentMode===Constant.MusicMode?1:2))),now=Date.now()
        desktop.level=v
        if(!pendingMark&&now-lastSample<65)return
        lastSample=now
        desktop.appendLevel(v)
        if(pendingMark){desktop.confirmMark();pendingMark=false}
    }
    function volume(v){if(nativeState===0&&typeof v==="number"&&isFinite(v))desktop.dbText=Math.floor(v)+" dB"}
    Connections {
        target:host.mit
        enabled:host.currentMode!==Constant.MusicMode
        ignoreUnknownSignals:true
        onSigRecordState:host.acceptState(state)
        onSigRecordSpl:host.sample(spl)
        onSigRecordVolume:host.volume(volume)
        onSigRecordAngle:if(host.nativeState===0)desktop.angle=angle
        onSigSaveRecordFinished:host.savePending=false
    }
    Connections {
        target:host.music
        enabled:host.currentMode===Constant.MusicMode
        ignoreUnknownSignals:true
        onSigRecordState:host.acceptState(state)
        onSigRecordSpl:host.sample(spl)
        onSigRecordVolume:host.volume(volume)
        onSigSaveRecordFinished:host.savePending=false
    }
    Connections {
        target:host.meetingPage
        ignoreUnknownSignals:true
        onNeedAiMarkChanged:if(host.meetingPage.needAiMark&&host.nativeState===0)host.pendingMark=true
    }
    // Uses the existing project's local preview endpoint; the hidden OEM
    // transcript page is not selected, so its own preview timer stays idle.
    Timer {
        interval:6000;repeat:true;triggeredOnStart:true
        running:host.visible&&desktop.page===2&&host.nativeState===0&&host.currentMode!==Constant.MusicMode
        onTriggered:{
            if(host.requestPending)return
            host.requestPending=true
            var g=host.requestGeneration,x=new XMLHttpRequest()
            x.onreadystatechange=function(){
                if(x.readyState!==XMLHttpRequest.DONE)return
                host.requestPending=false
                if(g!==host.requestGeneration||host.nativeState!==0)return
                try{
                    var v=JSON.parse(x.responseText)
                    host.liveStatus=v.message||"正在监听"
                    if(v.text)host.liveText=(host.liveText+"\n"+v.text).slice(-1200)
                }catch(e){host.liveStatus="实时转写暂不可用"}
            }
            x.open("POST","http://127.0.0.1:18862/control/live-preview")
            x.setRequestHeader("Content-Type","application/json")
            x.setRequestHeader("X-E1-Local-Control","1")
            x.send("{}")
        }
    }
    Desktop{
        id:desktop;anchors.fill:parent
        clockText:host.device?host.device.curTime:""
        modeText:host.label()
        durationText:host.duration()
        recordState:host.nativeState
        directionAvailable:host.currentMode>=1&&host.currentMode<=3
        halfRadar:host.currentMode===2||host.currentMode===Constant.MusicMode
        transcriptText:host.liveText
        transcriptStatus:host.currentMode===Constant.MusicMode?"音乐模式暂不支持实时转写":host.liveStatus
        quickMode:host.currentMode
        quickBusy:host.busy()
        onQuickBrightnessSet:{
            if(host.device){
                if(typeof host.device.slotSetBrightness==="function")host.device.slotSetBrightness(value)
                else if(typeof host.device.setBrightness==="function")host.device.setBrightness(value)
            }
        }
        onQuickVolumeSet:{
            if(host.device){
                if(typeof host.device.slotSetVolume==="function")host.device.slotSetVolume(value)
                else if(typeof host.device.setVolume==="function")host.device.setVolume(value)
            }
        }
        onQuickModeSelected:{
            if(!host.busy()&&host.globalState&&host.mit){
                host.globalState.sessionMode=mode
                if(typeof host.mit.slotChooseRecordMode==="function")host.mit.slotChooseRecordMode(mode)
            }
        }
        statusComponent:Component{
            Row{
                spacing:4;height:24
                Image{visible:host.device&&host.device.headset;width:24;height:24;source:"qrc:/sogou/images/ic_headset.png"}
                Image{visible:host.bluetooth&&host.bluetooth.isBtOn;width:18;height:24;source:"qrc:/sogou/images/ic_bluetooth.png"}
                Image{visible:host.globalState&&host.globalState.wifi;width:24;height:24;source:visible?(host.globalState.curWifiExist?"qrc:/sogou/images/ic_signal_wifi_"+host.globalState.curWifiLevel+".png":"qrc:/sogou/images/ic_signal_wifi_4_bar_no.png"):""}
                Image{
                    width:42;height:24
                    source:!host.device?"":host.globalState&&host.globalState.isShowBatPercent?"qrc:/sogou/images/status_bar_ic_ele_percent.png":"qrc:/sogou/images/"+(host.device.isCharge?"status_bar_ic_ic_battery_charging_":"status_bar_ic_ele_")+Math.min(100,Math.ceil(host.device.batPercent/10)*10)+".png"
                    Text{anchors.centerIn:parent;visible:host.globalState&&host.globalState.isShowBatPercent;text:host.device?host.device.batPercent:"";font.pixelSize:14;color:host.device&&host.device.isCharge?"#30D158":"white"}
                }
            }
        }
        onOpenNativePage:{
            if(!Routes.open(key,{stack:host.nativeStack,mit:host.mit,globalState:host.globalState,busy:host.busy}))notice.show(key)
        }
    }
    Rectangle{
        id:notice;anchors.horizontalCenter:parent.horizontalCenter;y:238;width:292;height:60;radius:15;color:"#303033";visible:false
        function show(key){message.text=host.busy()?"请先结束录音并保存":"该功能暂时无法打开";visible=true;hideTimer.restart()}
        Text{id:message;anchors.centerIn:parent;color:"white";font.pixelSize:18}
        Timer{id:hideTimer;interval:2200;onTriggered:notice.visible=false}
    }
}
