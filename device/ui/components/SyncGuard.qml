import QtQuick 2.7
Item {
    id: guard
    property var state:null
    property var engines:[]
    property string session:Date.now().toString()+"-"+Math.random().toString(36).slice(2)
    property int sequence:0
    property var engineStates:[2,2,2,2]
    property var pending:[false,false,false,false]
    property var request:null
    property string lastSent:""
    function changed(i,s){
        if(typeof s!=="number"||(s!==0&&s!==1&&s!==2)){engineStates[i]=-1}
        else {engineStates[i]=s;if(s===0||s===1)pending[i]=true}
        send(true)
    }
    function saved(i){pending[i]=false;send(true)}
    function current(){
        if(!state||engines.length!==4||!engines[0]||!engines[1]||!engines[2]||!engines[3])return "unknown"
        var paused=false,active=false,waiting=false
        // Only the two OEM engines confirmed to expose slotGetRecordState.
        // Memo and simultaneous translation use their native signals.
        try{
            for(var i=0;i<2;i++){
                var s=engines[i].slotGetRecordState()
                if(s!==0&&s!==1&&s!==2)return "unknown"
                engineStates[i]=s
            }
            for(var j=0;j<4;j++){
                if(engineStates[j]===0)active=true
                else if(engineStates[j]===1)paused=true
                else if(engineStates[j]!==2)return "unknown"
                if(pending[j])waiting=true
            }
            if(active||state.isMemoRecording)return "recording"
            if(paused)return "paused"
            if(state.isRecording)return "recording"
            if(waiting)return "saving"
            return "idle"
        }catch(e){return "unknown"}
    }
    function send(urgent){
        var now=current()
        if(request){
            if(!urgent&&now===lastSent)return
            var prev=request;request=null;prev.abort()
        }
        var x=new XMLHttpRequest();request=x;lastSent=now
        x.onreadystatechange=function(){if(x.readyState===XMLHttpRequest.DONE&&request===x)request=null}
        x.open("POST","http://127.0.0.1:18862/control/sync/recorder")
        x.setRequestHeader("Content-Type","application/json")
        x.setRequestHeader("X-E1-Local-Control","1")
        x.send(JSON.stringify({session:session,seq:++sequence,state:now}))
    }
    onEnginesChanged:send(true)
    Timer{interval:1000;repeat:true;running:true;triggeredOnStart:true;onTriggered:guard.send(false)}
    Timer{interval:2000;repeat:true;running:true;onTriggered:if(guard.request){var x=guard.request;guard.request=null;x.abort()}}
    Connections{target:guard.state;onIsRecordingChanged:guard.send(true);onIsMemoRecordingChanged:guard.send(true)}
    Connections{target:guard.engines.length===4?guard.engines[0]:null;onSigRecordState:guard.changed(0,state);onSigSaveRecordFinished:guard.saved(0)}
    Connections{target:guard.engines.length===4?guard.engines[1]:null;onSigRecordState:guard.changed(1,state);onSigSaveRecordFinished:guard.saved(1)}
    Connections{target:guard.engines.length===4?guard.engines[2]:null;onSigRecordState:guard.changed(2,state);onSigSaveRecordFinished:guard.saved(2)}
    Connections{target:guard.engines.length===4?guard.engines[3]:null;onSigRecordState:guard.changed(3,state);onSigSaveRecordFinished:guard.saved(3)}
}
