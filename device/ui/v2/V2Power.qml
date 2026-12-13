import QtQuick 2.9
// Native system calls only; no shell command and no forced power-off.
// Each recording engine owns its save operation. Wait for the user to stop and
// for its save-finished event before allowing either power action.
Item {
    id:root
    signal dismiss()
    property var device
    property var globalState
    property var mit
    property var music
    property var memo
    property var translation
    property bool mitPending:false
    property bool musicPending:false
    property bool memoPending:false
    property bool translationPending:false
    property string message:""
    function engineBusy(e){
        if(!e)return true
        try{return e.slotGetRecordState()!==2}catch(err){return false}
    }
    function request(action){
        if(!device||!globalState){message="设备状态暂不可用";return}
        if(globalState.isRecording||globalState.isMemoRecording||mitPending||musicPending||memoPending||translationPending||engineBusy(mit)||engineBusy(music)){
            message="请先停止录音，等待保存完成";return
        }
        var name=action==="shutdown"?"slotSysPoweroff":"slotSysReboot"
        if(typeof device[name]!=="function"){message="当前系统不支持此操作";return}
        message=action==="shutdown"?"正在关机…":"正在重启…"
        try{device[name]()}catch(e){message="操作失败，请重试"}
    }
    Connections{target:root.mit;ignoreUnknownSignals:true;onSigRecordState:if(state===0)root.mitPending=true;onSigSaveRecordFinished:root.mitPending=false}
    Connections{target:root.music;ignoreUnknownSignals:true;onSigRecordState:if(state===0)root.musicPending=true;onSigSaveRecordFinished:root.musicPending=false}
    Connections{target:root.memo;ignoreUnknownSignals:true;onSigRecordState:if(state===0)root.memoPending=true;onSigSaveRecordFinished:root.memoPending=false}
    Connections{target:root.translation;ignoreUnknownSignals:true;onSigRecordState:if(state===0)root.translationPending=true;onSigSaveRecordFinished:root.translationPending=false}
    Rectangle{anchors.fill:parent;color:"#000"}
    Rectangle{x:12;y:12;width:296;height:36;radius:18;color:"#1C1C1E"
        Text{anchors.centerIn:parent;text:"取消";color:"#DDD";font.pixelSize:18}
        MouseArea{anchors.fill:parent;onClicked:root.dismiss()}
    }
    Repeater{
        model:[["关机","shutdown","#FF453A"],["重启","reboot","#303033"]]
        delegate:Item{x:20+index*148;y:90;width:132;height:168
            Rectangle{anchors.horizontalCenter:parent.horizontalCenter;width:110;height:110;radius:55;color:modelData[2]
                Canvas{anchors.centerIn:parent;width:64;height:64;onPaint:{
                    var c=getContext("2d");c.clearRect(0,0,width,height);c.strokeStyle="#FFF";c.lineWidth=6;c.lineCap="round";c.beginPath()
                    if(index===0){c.moveTo(32,5);c.lineTo(32,32);c.stroke();c.beginPath();c.arc(32,32,24,-0.95,4.09,false);c.stroke()}
                    else{c.arc(32,32,24,-0.7,Math.PI*1.75,false);c.stroke();c.beginPath();c.moveTo(49,6);c.lineTo(49,21);c.lineTo(34,21);c.stroke()}
                }}
            }
            Text{anchors.horizontalCenter:parent.horizontalCenter;y:125;text:modelData[0];font.pixelSize:26;color:"white"}
            MouseArea{anchors.fill:parent;onClicked:root.request(modelData[1])}
        }
    }
    Text{x:12;y:270;width:296;wrapMode:Text.Wrap;color:"#FF9500";font.pixelSize:16;text:root.message;horizontalAlignment:Text.AlignHCenter}
}
