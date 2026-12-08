import QtQuick 2.7
Item{
    id:root
    property var state:null
    property var device:null
    property var app:null
    property var engines:[]
    SyncGuard{state:root.state;engines:root.engines}
    // New clock module never calls the OEM automatic time service.
    property bool loaded:false
    property bool settingBusy:false
    property bool savedAuto:true
    property bool applying:false
    function readSetting(){
        if(!state||settingBusy||loaded)return
        settingBusy=true
        var x=new XMLHttpRequest()
        x.onreadystatechange=function(){
            if(x.readyState!==XMLHttpRequest.DONE)return
            settingBusy=false
            if(x.status!==200)return
            try{var v=JSON.parse(x.responseText);if(typeof v.enabled!=="boolean")return
                applying=true;savedAuto=v.enabled;state.isat=savedAuto;loaded=true;applying=false
                if(savedAuto)requestClock()
            }catch(e){}
        }
        x.open("GET","http://127.0.0.1:18862/control/clock");x.send()
    }
    function saveSetting(){
        if(!loaded||applying||settingBusy)return
        settingBusy=true
        var want=state.isat,x=new XMLHttpRequest()
        x.onreadystatechange=function(){
            if(x.readyState!==XMLHttpRequest.DONE)return
            settingBusy=false
            if(x.status===200){savedAuto=want;if(state.isat!==savedAuto)saveSetting();return}
            applying=true;state.isat=savedAuto;applying=false;status="设置保存失败，请重试"
        }
        x.open("POST","http://127.0.0.1:18862/control/clock")
        x.setRequestHeader("Content-Type","application/json");x.setRequestHeader("X-E1-Local-Control","1")
        x.send(JSON.stringify({enabled:want}))
    }
    Timer{interval:1500;repeat:true;running:!root.loaded;triggeredOnStart:true;onTriggered:root.readSetting()}
    property string status:"等待联网"
    property var clockRequest:null
    property int clockGeneration:0
    function cancelClock(){
        reconnectDelay.stop()
        clockGeneration++
        if(clockRequest){clockRequest.abort();clockRequest=null}
        status=state&&state.isat?"录音中，稍后校时":"手动设置"
    }
    function requestClock(){
        if(!loaded||!state||!state.isat||clockRequest||reconnectDelay.running)return
        if(state.isRecording||state.isMemoRecording){status="录音中，稍后校时";return}
        if(!state.curWifiExist){status="未连接网络，保留当前时间";return}
        var xhr=new XMLHttpRequest(), gen=++clockGeneration
        clockRequest=xhr;status="正在校时…"
        xhr.onreadystatechange=function(){
            if(xhr.readyState!==XMLHttpRequest.DONE||gen!==clockGeneration)return
            clockRequest=null
            if(!state.isat||!state.curWifiExist)return
            if(state.isRecording||state.isMemoRecording){status="录音中，稍后校时";return}
            if(xhr.status!==200){status="校时不可用，保留当前时间";return}
            try{
                var ms=JSON.parse(xhr.responseText).unix_ms, d=new Date(ms), now=new Date()
                if(typeof ms!=="number"||!isFinite(ms)||d.getFullYear()<2025||d.getFullYear()>2037)throw "invalid"
                if(Math.abs(ms-now.getTime())>3000){
                    if(d.toDateString()!==now.toDateString())device.slotSetDate(d.getFullYear(),d.getMonth()+1,d.getDate())
                    device.slotSetTime(d.getHours(),d.getMinutes(),d.getSeconds())
                    app.flashTime()
                }
                status=Math.abs(Date.now()-ms)<10000?"校时成功":"时间未确认，请手动检查"
            }catch(e){status="校时失败，请检查当前时间"}
        }
        xhr.open("GET","http://127.0.0.1:18861/time")
        xhr.send()
        clockTimeout.restart()
    }
    Timer{
        id:reconnectDelay;interval:3500;repeat:false
        onTriggered:{reconnectDelay.stop();root.requestClock()}
    }
    Timer{
        id:clockTimeout;interval:6000;repeat:false
        onTriggered:if(clockRequest){clockGeneration++;clockRequest.abort();clockRequest=null;status="校时超时，保留当前时间"}
    }
    Timer{
        interval:status==="校时成功"?43200000:60000;running:!!state&&state.isat;repeat:true
        onTriggered:root.requestClock()
    }
    Connections{
        target:state
        onIsatChanged:{root.saveSetting();if(state.isat)root.requestClock();else root.cancelClock()}
        onCurWifiExistChanged:{
            if(state.curWifiExist&&state.isat){
                root.status="网络已连接，等待校时"
                reconnectDelay.restart()
            }else if(!state.curWifiExist){
                root.cancelClock()
                if(state.isat)root.status="未连接网络，保留当前时间"
            }
        }
        onIsRecordingChanged:if(state.isRecording&&clockRequest)root.cancelClock()
        onIsMemoRecordingChanged:if(state.isMemoRecording&&clockRequest)root.cancelClock()
    }

}
