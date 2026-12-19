package org.sogoupromise.asrpoc;

import android.graphics.*;
import android.graphics.drawable.Drawable;

/** Compact two-state local file and cloud status glyphs. Never use the
 * cloud symbol as an assertion when no current server receipt is known. */
final class RecordStorageGlyph extends Drawable{
    private final Paint paint=new Paint(Paint.ANTI_ALIAS_FLAG);
    private final boolean local;private final int cloud;
    RecordStorageGlyph(boolean l,int c){local=l;cloud=c;}
    @Override public void draw(Canvas canvas){
        Rect b=getBounds();canvas.save();canvas.translate(b.left,b.top);
        canvas.scale(b.width()/44f,b.height()/20f);
        paint.setStrokeWidth(1.7f);paint.setStrokeCap(Paint.Cap.ROUND);paint.setStrokeJoin(Paint.Join.ROUND);
        paint.setStyle(Paint.Style.STROKE);paint.setColor(local?0xffcad7e3:0xff666666);
        Path file=new Path();file.moveTo(4,2);file.lineTo(12,2);file.lineTo(17,7);file.lineTo(17,18);file.lineTo(4,18);file.close();
        canvas.drawPath(file,paint);canvas.drawLine(12,2,12,7,paint);canvas.drawLine(12,7,17,7,paint);
        canvas.drawLine(7,11,14,11,paint);canvas.drawLine(7,14,12,14,paint);
        paint.setColor(cloud==1?0xffcad7e3:cloud==0?0xff666666:0xffa5adb7);
        Path cloudPath=new Path();cloudPath.moveTo(28,16);cloudPath.cubicTo(22,16,22,8,28,8);
        cloudPath.cubicTo(29,1,39,1,40,9);cloudPath.cubicTo(46,9,45,16,39,16);cloudPath.close();
        canvas.drawPath(cloudPath,paint);
        if(cloud<0){paint.setStyle(Paint.Style.FILL);canvas.drawCircle(34,10,1.1f,paint);}
        canvas.restore();
    }
    @Override public void setAlpha(int a){paint.setAlpha(a);}
    @Override public void setColorFilter(ColorFilter f){paint.setColorFilter(f);}
    @Override public int getOpacity(){return PixelFormat.TRANSLUCENT;}
}
