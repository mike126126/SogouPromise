import QtQuick 2.9
Canvas {
    id: glyph
    property string kind: ""
    onKindChanged: requestPaint()
    onWidthChanged: requestPaint()
    onHeightChanged: requestPaint()
    onPaint: {
        var c=getContext("2d")
        c.clearRect(0,0,width,height)
        c.save(); c.scale(width/48,height/48)
        c.strokeStyle="#FFFFFF";c.fillStyle="#FFFFFF";c.lineWidth=3.4;c.lineCap="round";c.lineJoin="round"
        function line(a){c.beginPath();c.moveTo(a[0],a[1]);for(var i=2;i<a.length;i+=2)c.lineTo(a[i],a[i+1]);c.stroke()}
        function circle(x,y,r){c.beginPath();c.arc(x,y,r,0,2*Math.PI,false);c.stroke()}
        function dot(x,y,r){c.beginPath();c.arc(x,y,r,0,2*Math.PI,false);c.fill()}
        function arc(x,y,r,a,b){c.beginPath();c.arc(x,y,r,a,b,false);c.stroke()}
        function box(x,y,w,h){c.strokeRect(x,y,w,h)}
        function gear(){circle(24,24,13);circle(24,24,5);for(var i=0;i<8;i++){var a=i*Math.PI/4;line([24+14*Math.cos(a),24+14*Math.sin(a),24+19*Math.cos(a),24+19*Math.sin(a)])}}
        function bars(){for(var i=0;i<7;i++){var h=[10,24,35,43,29,17,10][i];line([6+i*6,24-h/2,6+i*6,24+h/2])}}
        switch(kind){
        case "files":line([5,38,5,12,18,12,23,17,43,17,43,38,5,38]);line([6,22,42,22]);break
        case "mode":bars();break
        case "noise":line([5,24,12,24,17,13,23,35,28,20,33,24,43,24]);line([9,8,39,40]);break
        case "memo":box(18,5,12,25);arc(24,26,13,0,Math.PI);line([24,39,24,45]);line([17,45,31,45]);break
        case "recordSettings":for(var i=0;i<3;i++){var y=10+i*14,x=[15,33,22][i];line([5,y,43,y]);dot(x,y,5)}break
        case "wifi":arc(24,32,23,Math.PI*1.23,Math.PI*1.77);arc(24,32,15,Math.PI*1.23,Math.PI*1.77);arc(24,32,7,Math.PI*1.23,Math.PI*1.77);dot(24,34,3);break
        case "bluetooth":line([24,4,24,44,37,32,11,12]);line([11,36,37,16,24,4]);break
        case "binding":box(13,4,22,40);line([19,8,29,8]);dot(24,39,2);line([18,23,23,28,31,18]);break
        case "sync":arc(18,25,12,Math.PI/2,Math.PI*1.65);arc(31,23,11,Math.PI*1.15,Math.PI/2+Math.PI*2);line([10,36,38,36]);line([24,30,24,13,17,20]);line([24,13,31,20]);break
        case "queue":for(var i=0;i<3;i++){dot(8,10+i*14,2.5);line([17,10+i*14,42,10+i*14])}break
        case "history":arc(24,24,17,-2.35,3.8);line([6,6,6,19,19,19]);line([24,12,24,24,31,29]);break
        case "server":for(var i=0;i<2;i++){box(5,8+i*18,38,14);dot(36,15+i*18,2)}break
        case "general":gear();break
        case "storage":box(6,8,36,32);line([6,28,42,28]);dot(34,34,2.5);break
        case "brightness":circle(24,24,10);for(var i=0;i<8;i++){var a=i*Math.PI/4;line([24+15*Math.cos(a),24+15*Math.sin(a),24+21*Math.cos(a),24+21*Math.sin(a)])}break
        case "sound":line([5,18,13,18,25,7,25,41,13,30,5,30,5,18]);arc(25,24,12,-0.85,0.85);arc(25,24,20,-0.85,0.85);break
        case "date":circle(24,24,19);line([24,11,24,24,33,29]);break
        case "about":circle(24,24,19);dot(24,14,2.5);line([24,22,24,34]);break
        case "music":line([19,36,19,9,40,4,40,30]);line([19,17,40,12]);dot(12,36,6);dot(33,30,6);break
        case "translate":c.font="bold 23px sans-serif";c.fillText("文",3,24);c.fillText("A",25,42);break
        case "internal":box(14,6,20,28);line([19,6,19,1]);line([29,6,29,1]);line([24,34,24,45]);break
        default:circle(24,24,17)
        }
        c.restore()
    }
}
