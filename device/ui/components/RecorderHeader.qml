import QtQuick 2.9
import QtQuick.Controls 2.2
import com.sogou.Constant 1.0

// Only used as the header of the recording home page.
// Native properties and signals are inherited from its Loader's QML context.
Rectangle {
    id: bar
    width: 320
    height: 40
    color: "#000000"

    function labelForMode(mode) {
        if (mode === Constant.MeetingMode) return "会议模式"
        if (mode === Constant.TrainingMode) return "听课模式"
        if (mode === Constant.InterviewMode) return "采访模式"
        if (mode === Constant.MusicMode) return "音乐模式"
        return ""
    }
    Text {
        id: timeDisplay
        x: 8; y: 3; width: 66; height: 22
        font.pixelSize: 22
        color: "#F5F3EE"
        text: devManage.curTime
    }
    Text {
        id: modeLabel
        x: 70; y: 6; height: 22
        width: Math.max(0, statusIcons.x - x - 6)
        verticalAlignment: Text.AlignVCenter
        font.pixelSize: 20
        color: timeDisplay.color
        elide: Text.ElideRight
        text: bar.labelForMode(mITRecordManage.recordMode)
    }
    Row {
        id: statusIcons
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.topMargin: 5
        height: 24
        spacing: 4
        Image {
            visible: devManage.headset
            width: 24; height: 24
            source: "qrc:/sogou/images/ic_headset.png"
        }
        Image {
            visible: btManager.isBtOn
            width: 18; height: 24
            source: "qrc:/sogou/images/ic_bluetooth.png"
        }
        Image {
            visible: global.wifi
            width: 24; height: 24
            source: global.wifi ? (global.curWifiExist ? "qrc:/sogou/images/ic_signal_wifi_" + global.curWifiLevel + ".png" : "qrc:/sogou/images/ic_signal_wifi_4_bar_no.png") : ""
        }
        Image {
            id: batteryIcon
            width: 42
            height: 24
            Text {
                id: batPercent
                visible: global.isShowBatPercent
                anchors.verticalCenter: parent.verticalCenter
                anchors.right: parent.right
                anchors.horizontalCenter: parent.horizontalCenter
                anchors.horizontalCenterOffset: -2
                verticalAlignment: Text.AlignVCenter
                horizontalAlignment: Text.AlignHCenter
                color: devManage.isCharge ? "#5BF3B1" : ((devManage.batPercent
                                                          <= 20) ? "#FF3030" : "#FFFFFF")
                text: JSON.stringify(devManage.batPercent)
                font.pixelSize: 14
                font.weight: Font.Medium
                font.bold: true
            }

            Component.onCompleted: {
                calcuBatterIcon()
            }

            Connections {
                target: devManage
                onChargeStateChanged: calcuBatterIcon()
                onBatPercentChange: calcuBatterIcon()
            }

            Connections {
                target: global
                onIsShowBatPercentChanged: calcuBatterIcon()
            }
        }
    }

    function calcuBatterIcon() {
        if (global.isShowBatPercent) {
            batteryIcon.source = "qrc:/sogou/images/status_bar_ic_ele_percent.png"
        } else {
            if (devManage.isCharge)
                batteryIcon.source = "qrc:/sogou/images/status_bar_ic_ic_battery_charging_"
                        + JSON.stringify(
                            Math.floor(devManage.batPercent / 10) * 10
                            + (Math.floor(
                                   devManage.batPercent % 10) ? 10 : 0)) + ".png"
            else
                batteryIcon.source = "qrc:/sogou/images/status_bar_ic_ele_" + JSON.stringify(
                            Math.floor(devManage.batPercent / 10) * 10
                            + (Math.floor(
                                   devManage.batPercent % 10) ? 10 : 0)) + ".png"
        }
    }
}
