import QtQuick 2.9
Item {
    id: root
    width:320;height:320;clip:true
    property string clockText:""
    property string modeText:""
    property string durationText:"00:00:00"
    property string dbText:"— dB"
    property real level:0
    property real angle:0
    property bool directionAvailable:false
    property bool halfRadar:false
    property int recordState:2
    property bool blinkOn:true
    property bool idleSamplesAvailable:false
    property bool showHeader:true
    // The native header adapter provides the actual right-hand status icons.
    property Component statusComponent
    function appendLevel(v){wave.appendLevel(v)}
    function confirmMark(){wave.confirmMark()}
    Timer {interval:500;repeat:true;running:root.recordState===1;onTriggered:root.blinkOn=!root.blinkOn;onRunningChanged:if(!running)root.blinkOn=true}
    Rectangle{anchors.fill:parent;color:"#000"}
    Text{id:clock;x:12;y:5;visible:root.showHeader;text:root.clockText;color:"white";font.pixelSize:16;font.bold:true}
    Rectangle {
        x:clock.x+clock.implicitWidth+6;y:5;height:24;radius:12;color:"#242426"
        width:Math.max(0,Math.min(mode.implicitWidth+16,status.x-x-6))
        visible:root.showHeader&&root.modeText.length>0&&width>8
        Text{id:mode;anchors.centerIn:parent;width:Math.max(0,parent.width-12);elide:Text.ElideRight;text:root.modeText;color:"#FF9500";font.pixelSize:14;horizontalAlignment:Text.AlignHCenter}
    }
    Loader{id:status;anchors.right:parent.right;anchors.rightMargin:10;y:4;visible:root.showHeader;sourceComponent:root.statusComponent}
    Text{
        x:10;y:31;width:300;height:81;text:root.durationText;color:"white";font.pixelSize:76
        font.family:"DejaVu Sans Mono";fontSizeMode:Text.HorizontalFit;minimumPixelSize:48
        horizontalAlignment:Text.AlignHCenter;verticalAlignment:Text.AlignVCenter
    }
    Row{
        x:14;y:124;spacing:2.4
        Repeater{model:26;Rectangle{width:6.3;height:14;radius:2.5;color:root.recordState!==1&&index<Math.round(Math.max(0,Math.min(1,root.level))*26)?(index<18?"#30D158":index<23?"#FFD60A":"#FF453A"):"#39393B"}}
    }
    Text{x:248;y:120;width:60;text:root.dbText;color:"#AAA";font.pixelSize:15;horizontalAlignment:Text.AlignRight}
    RecordingWave{id:wave;x:14;y:156;width:160;height:132;recordState:root.recordState;hasLiveIdleSamples:root.idleSamplesAvailable}
    Canvas {
        id:radar;x:179;y:159;width:126;height:126
        onPaint:{
            var c=getContext("2d"),r=width/2-1,cx=width/2,cy=height/2
            c.clearRect(0,0,width,height);c.strokeStyle="#3A3A3C";c.lineWidth=1
            for(var i=1;i<=3;i++){c.beginPath();c.arc(cx,cy,r*i/3,root.halfRadar?Math.PI:0,Math.PI*2,false);c.stroke()}
            for(var j=0;j<4;j++){var a=j*Math.PI/4;c.beginPath();c.moveTo(cx-r*Math.cos(a),cy-r*Math.sin(a));c.lineTo(root.halfRadar&&j>0?cx:cx+r*Math.cos(a),root.halfRadar&&j>0?cy:cy+r*Math.sin(a));c.stroke()}
            if(root.directionAvailable&&root.recordState!==1&&root.level>0){
                var angle=(-root.angle-90)*Math.PI/180, rr=r*Math.max(.15,Math.min(1,root.level))
                c.beginPath();c.moveTo(cx,cy);c.arc(cx,cy,rr,angle-.32,angle+.32,false);c.closePath();c.fillStyle="#6A451B";c.fill()
                c.beginPath();c.arc(cx+rr*Math.cos(angle),cy+rr*Math.sin(angle),3.5,0,Math.PI*2,false);c.fillStyle="#FF9500";c.fill()
            }
            c.beginPath();c.arc(cx,cy,12,0,Math.PI*2,false);c.fillStyle=root.recordState===2?"#30D158":root.recordState===1&&!root.blinkOn?"#000000":"#FF453A";c.fill()
        }
        Connections{target:root;onRecordStateChanged:radar.requestPaint();onBlinkOnChanged:radar.requestPaint();onAngleChanged:radar.requestPaint();onLevelChanged:radar.requestPaint();onDirectionAvailableChanged:radar.requestPaint();onHalfRadarChanged:radar.requestPaint()}
    }
    Text{x:14;y:285;color:"#FFD60A";font.pixelSize:13;visible:wave.markCount>0&&root.recordState!==2;text:"⚑ "+wave.markCount}
    Row{anchors.horizontalCenter:parent.horizontalCenter;y:304;spacing:6;Repeater{model:3;Rectangle{width:6;height:6;radius:3;color:index===1?"#FFFFFF":"#444444"}}}
}
