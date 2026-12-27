import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Animated, Easing, Image, Keyboard, Modal, PanResponder, Pressable, ScrollView, StyleSheet, View, useWindowDimensions, type ImageSourcePropType } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { FloatingPalette, useAppearance } from '../theme/AppearanceContext';
import { settle, useMotion } from '../theme/MotionContext';
import { floatShadow } from '../theme/light';
import { TYPE } from '../theme/tokens';
import { WindowPicture } from '../pictures/WindowPicture';
import type { WindowKind } from '../pictures/windowDrawings';
import { ButtonRow, SheetFoot } from './ButtonRow';
import { InfoTip } from './InfoTip';
import { NoArrival } from './Moving';
import { Text } from './Text';

/** How far the head has to be pulled down before the sheet lets go. */
const PULL_TO_CLOSE = 90;

/** A brand's logo as a white bitmap, and the colours of the tile it stands on. */
export interface SheetLogo {
  source: ImageSourcePropType;
  tile: string;
  ink: string;
}

/**
 * A window that comes up from the foot of the screen (GlimStone's sheet): a
 * grip, for a question the picture of what it does, the title, what it holds,
 * and its buttons in a foot at the end. A tap on the scrim, the back gesture or
 * pulling the head down closes it.
 */
export function Sheet({
  visible,
  art,
  logo,
  title,
  info,
  sub,
  onClose,
  onBack,
  held = false,
  foot,
  children,
}: {
  visible: boolean;
  /** The picture of what the answer does, on a band across the head. */
  art?: WindowKind;
  /** The logo of the brand the sheet is about, in the picture's place. */
  logo?: SheetLogo;
  title: string;
  info?: string;
  /** The one line under the title that says what follows from the answer. */
  sub?: string;
  onClose: () => void;
  /** Where the back gesture goes instead of closing, such as out of a submenu. */
  onBack?: () => void;
  /** Holds unsaved work: a tap beside the sheet, a pull or the back gesture
   *  leaves it open, and only its own buttons close it. */
  held?: boolean;
  foot?: ReactNode;
  children?: ReactNode;
}) {
  const { c, dark, corners } = useAppearance();
  const { motion } = useMotion();
  const { height } = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const staged = !!(art || logo);
  const drop = useRef(new Animated.Value(height)).current;
  // The pull is built once, so it reads what changes through here.
  const live = useRef({ onClose, motion, height, held });
  live.current = { onClose, motion, height, held };
  // A modal's window is covered by the keyboard instead of resized, so the
  // sheet rises by the keyboard's height itself.
  const [keyboard, setKeyboard] = useState(0);
  useEffect(() => {
    const shown = Keyboard.addListener('keyboardDidShow', (e) => setKeyboard(e.endCoordinates.height));
    const hidden = Keyboard.addListener('keyboardDidHide', () => setKeyboard(0));
    return () => {
      shown.remove();
      hidden.remove();
    };
  }, []);

  useEffect(() => {
    if (!visible) return;
    drop.setValue(motion === 'off' ? 0 : height);
    settle(drop, 0, motion);
  }, [visible, drop, height, motion]);

  const leave = () => {
    const { onClose: close, motion: m, height: h, held: kept } = live.current;
    if (kept) {
      settle(drop, 0, m);
      return;
    }
    if (m === 'off') {
      close();
      return;
    }
    Animated.timing(drop, { toValue: h, duration: 150, easing: Easing.bezier(0.4, 0, 0.2, 1), useNativeDriver: true }).start(close);
  };

  const pull = useRef(
    PanResponder.create({
      onMoveShouldSetPanResponder: (_, g) => g.dy > 6 && Math.abs(g.dy) > Math.abs(g.dx),
      onPanResponderMove: (_, g) => drop.setValue(Math.max(0, g.dy)),
      onPanResponderRelease: (_, g) => (g.dy > PULL_TO_CLOSE ? leave() : settle(drop, 0, live.current.motion)),
      onPanResponderTerminate: () => settle(drop, 0, live.current.motion),
    }),
  ).current;

  return (
    <Modal visible={visible} transparent statusBarTranslucent animationType="none" onRequestClose={onBack ?? leave}>
      <NoArrival>
        <Animated.View
          style={[
            StyleSheet.absoluteFill,
            { backgroundColor: c.scrim, opacity: drop.interpolate({ inputRange: [0, height], outputRange: [1, 0] }) },
          ]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={leave} />
        </Animated.View>
        <Animated.View
          accessibilityViewIsModal
          style={[
            styles.sheet,
            {
              bottom: 8 + (keyboard || insets.bottom),
              maxHeight: height - insets.top - 48 - keyboard,
              borderRadius: corners.card.borderRadius + 4,
              backgroundColor: c.overlay,
              boxShadow: floatShadow(dark),
              transform: [{ translateY: drop }],
            },
          ]}
        >
          <FloatingPalette>
            <View {...pull.panHandlers}>
              <View style={staged ? [styles.stage, { backgroundColor: c.surface2 }] : styles.pull}>
                <View style={[styles.grip, { backgroundColor: c.toggleOff }]} />
                {logo ? (
                  <View style={[styles.logo, { backgroundColor: logo.tile }]}>
                    <Image source={logo.source} style={styles.logoMark} tintColor={logo.ink} resizeMode="contain" />
                  </View>
                ) : art ? (
                  <WindowPicture kind={art} />
                ) : null}
              </View>
              <View style={[styles.shead, staged ? styles.under : null]}>
                <View style={styles.titleLine}>
                  <Text style={[styles.title, { color: c.text }]} accessibilityRole="header">
                    {title}
                  </Text>
                  {info ? <InfoTip text={info} /> : null}
                </View>
                {sub ? (
                  <Text style={[styles.sub, { color: c.textSub }]} accessibilityLiveRegion="polite">
                    {sub}
                  </Text>
                ) : null}
              </View>
            </View>
            {children ? (
              <ScrollView style={styles.sbody} contentContainerStyle={styles.sbodyIn} keyboardShouldPersistTaps="handled">
                {children}
              </ScrollView>
            ) : null}
            {foot ? (
              <View style={styles.sfoot}>
                <SheetFoot.Provider value>
                  <ButtonRow>{foot}</ButtonRow>
                </SheetFoot.Provider>
              </View>
            ) : null}
          </FloatingPalette>
        </Animated.View>
      </NoArrival>
    </Modal>
  );
}

const styles = StyleSheet.create({
  sheet: { position: 'absolute', left: 8, right: 8, overflow: 'hidden' },
  pull: { paddingTop: 8 },
  stage: { alignItems: 'center', paddingTop: 8, paddingBottom: 16 },
  logo: { width: 88, height: 88, borderRadius: 22, alignItems: 'center', justifyContent: 'center' },
  logoMark: { width: 52, height: 52 },
  grip: { width: 36, height: 4, borderRadius: 2, alignSelf: 'center', marginBottom: 12, opacity: 0.6 },
  shead: { gap: 6, paddingBottom: 12, paddingHorizontal: 20 },
  under: { paddingTop: 20 },
  titleLine: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  title: { flexShrink: 1, fontSize: 18, lineHeight: 23, fontWeight: '600', letterSpacing: -0.18 },
  sub: { fontSize: TYPE.body, lineHeight: 21 },
  sbody: { flexGrow: 0 },
  sbodyIn: { paddingTop: 4, paddingBottom: 16, paddingHorizontal: 20 },
  sfoot: { paddingTop: 12, paddingBottom: 20, paddingHorizontal: 20 },
});
