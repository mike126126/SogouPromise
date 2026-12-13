import QtQuick 2.9
import "NativeRoutes.js" as Routes

// Adapter for the original Qt Quick runtime; all native objects are injected by
// the locally rebuilt OEM entry point. Does not start or stop recording itself.
Item {
    id: bridge
    property var nativeStack
    property var mit
    property var music
    property var device
    property var globalState
    property var bluetooth
    property bool savePending:false
    property bool memoActive:globalState?globalState.isMemoRecording:false
    property int nativeState:2
    property int nativeMode:globalState?globalState.sessionMode:0
    property string db:"— dB"
    property real level:0
    property real angle:0
    property bool markPending:false
    property double lastSampleAt:0
    property string transcriptText:""
    property string transcriptStatus:""
    property Component rightStatus
    signal routeUnavailable(string key)
    signal powerActionRequested(string action)
    signal powerDismissed()
    function busy(){return nativeState!==2 || savePending || memoActive || (globalState&&globalState.isRecording)}
    function modeLabel(){
        // Numeric mode identities must come from the OEM Constant enum.
        // Actual host passes the translated mode text; do not guess IDs.
        return modeText
    }
    property string modeText:""
    function durationText(){
        var t=globalState?Math.max(0,Math.floor(globalState.recordTime)):0
        function pad(v){return v<10?"0"+v:""+v}
        return pad(Math.floor(t/3600))+":"+pad(Math.floor(t/60)%60)+":"+pad(t%60)
    }
    function acceptState(v){
        if(v!==0&&v!==1&&v!==2)return
        if(v===0&&nativeState===2){savePending=true;markPending=false;lastSampleAt=0;level=0;angle=0;db="— dB"}
        if(v===2){level=0;angle=0;db="— dB";markPending=false}
        nativeState=v
    }
    // Invoke from existing addSplData(spl, isAiTag), after the native Mark request.
    // It is a visualization of the OEM mark event, NOT a file persistence receipt.
    function acceptSample(spl,marked){
        if(nativeState!==0||typeof spl!=="number"||!isFinite(spl))return
        level=Math.max(0,Math.min(1,spl*(nativeMode===5?1:2)))
        markPending=markPending||!!marked
        var now=Date.now()
        if(!markPending&&now-lastSampleAt<65)return
        lastSampleAt=now
        desktop.appendLevel(level)
        if(markPending){desktop.confirmMark();markPending=false}
    }
    function acceptDb(volume){
        if(nativeState!==0||typeof volume!=="number"||!isFinite(volume))return
        db=Math.floor(volume)+" dB"
    }
    function acceptAngle(v){if(nativeState===0&&typeof v==="number"&&isFinite(v))angle=v}
    // Invoke only from matching native save completion, or a verified save-failure handler.
    function saved(){savePending=false}
    function showPower(){desktop.showPower()}
    Desktop {
        id:desktop;anchors.fill:parent
        clockText:bridge.device?bridge.device.curTime:""
        modeText:bridge.modeLabel()
        durationText:bridge.durationText()
        dbText:bridge.db;level:bridge.level;angle:bridge.angle
        directionAvailable:bridge.nativeMode>=1&&bridge.nativeMode<=3
        recordState:bridge.nativeState
        statusComponent:bridge.rightStatus
        transcriptText:bridge.transcriptText
        transcriptStatus:bridge.transcriptStatus
        onOpenNativePage:{
            if(!Routes.open(key,{stack:bridge.nativeStack,mit:bridge.mit,globalState:bridge.globalState,busy:bridge.busy}))
                bridge.routeUnavailable(key)
        }
        onPowerRequested:bridge.powerActionRequested(action)
        onClosePower:bridge.powerDismissed()
    }
}
