package org.sogoupromise.asrpoc;
public final class OemImagePathTest {
    private static void require(boolean v){if(!v)throw new AssertionError("OEM path validation");}
    public static void main(String[] args){
        require(OemImagePath.validRelative("2026.12/12.19/20261219_213751_238_doc.jpg",false));
        require(OemImagePath.validRelative("2026.12/12.19/20261219_215244_593_rec.jpg",true));
        require(!OemImagePath.validRelative("2026.12/12.19/20261219_215244_593_rec.jpg",false));
        require(!OemImagePath.validRelative("2026.12/12.18/20261219_215244_593_rec.jpg",true));
        require(!OemImagePath.validRelative("2026.12/12.19/../20261219_215244_593_rec.jpg",true));
        require(!OemImagePath.validRelative("2026.02/02.30/20260230_215244_593_rec.jpg",true));
        require(!OemImagePath.validRelative("2026.12/12.19/20261219_255244_593_rec.jpg",true));
    }
}
