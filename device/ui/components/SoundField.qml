import QtQuick 2.7
Item {
    id:root
    property real angle:0
    property int level:0
    property bool half:false
    property bool directional:true
    property bool compact:width<=145
    property bool indicateState:false
    property int recordState:2
    property bool blinkOn:true
    onIndicateStateChanged:field.requestPaint()
    onRecordStateChanged:field.requestPaint()
    onBlinkOnChanged:field.requestPaint()
    onAngleChanged: if(visible) field.requestPaint()
    onLevelChanged: if(visible) field.requestPaint()
    onHalfChanged: field.requestPaint()
    onDirectionalChanged: field.requestPaint()
    onVisibleChanged: if(visible) field.requestPaint()
    Rectangle {anchors.fill:parent;color:"#000000"}
    Text {visible:!root.compact;x:14;y:10;font.pixelSize:24;font.bold:true;color:"#F5F3EE";text:"声场"}
    Text {visible:!root.compact;anchors.right:parent.right;anchors.rightMargin:14;y:15;font.pixelSize:15;color:"#CAD7E3";text:root.half?"180° 拾音":"360° 拾音"}
    Canvas {
        id:field; x:root.compact?0:10;y:root.compact?0:42;width:root.compact?root.width:300;height:root.compact?root.width:226
        onPaint:{
            var c=getContext("2d"), cx=width/2, cy=root.compact?(root.half?height*0.78:height/2):(root.half?190:113), r=root.compact?width*0.48:(root.half?132:103)
            c.clearRect(0,0,width,height)
            c.lineWidth=1; c.strokeStyle="#555E68"
            for(var i=1;i<=4;i++){
                c.beginPath()
                c.arc(cx,cy,r*i/4,root.half?Math.PI:0,root.half?2*Math.PI:2*Math.PI,false)
                c.stroke()
            }
            c.beginPath();c.moveTo(cx-r,cy);c.lineTo(cx+r,cy);c.moveTo(cx,cy-r);c.lineTo(cx,root.half?cy:cy+r);c.stroke()
            var v=Math.max(0,Math.min(24,root.level))/24
            if(v>0&&(!root.indicateState||root.recordState!==2)){
                if(root.directional){
                    // Original widget used rotation 360-angle. Keep the same convention.
                    var a=(-root.angle-90)*Math.PI/180
                    c.beginPath();c.moveTo(cx,cy);c.arc(cx,cy,r*(0.18+0.82*v),a-0.32,a+0.32,false);c.closePath()
                    c.fillStyle="#303B47";c.fill();c.strokeStyle="#CAD7E3";c.stroke()
                    c.beginPath();c.moveTo(cx,cy);c.lineTo(cx+Math.cos(a)*r*v,cy+Math.sin(a)*r*v);c.lineWidth=2;c.stroke()
                }else{
                    c.beginPath();c.arc(cx,cy,r*v,Math.PI,2*Math.PI,false);c.strokeStyle="#CAD7E3";c.lineWidth=4;c.stroke()
                }
            }
            if(!root.indicateState||root.recordState!==1||root.blinkOn){
                c.beginPath();c.arc(cx,cy,root.indicateState?7.5:(root.compact?2.5:5),0,2*Math.PI,false);
                c.fillStyle=root.indicateState?(root.recordState===0||root.recordState===1?"#FF3B30":"#3AD97B"):"#CAD7E3";c.fill()
            }else{
                c.beginPath();c.arc(cx,cy,7.5,0,2*Math.PI,false);c.fillStyle="#000000";c.fill()
            }
        }
        onWidthChanged:requestPaint()
        onHeightChanged:requestPaint()
    }
    Text {visible:!root.compact; x:14;y:274;font.pixelSize:15;color:"#A5ADB7";text:root.directional?"声源方向 · 实时强度":"拾音强度 · 实时" }
    Text {visible:!root.compact; anchors.right:parent.right;anchors.rightMargin:14;y:274;font.pixelSize:16;color:"#F5F3EE";text:Math.round(Math.max(0,Math.min(24,root.level))/24*100)+"%" }
    Text {visible:root.compact;anchors.horizontalCenter:parent.horizontalCenter;anchors.bottom:parent.bottom;font.pixelSize:12;color:"#A5ADB7";text:root.directional?(root.half?"180°":"360°"):"拾音强度"}
}
