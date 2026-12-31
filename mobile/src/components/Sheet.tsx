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

/** A brand's logo as a bitmap, and the colours of the band it stands on. */
export interface SheetLogo {
  source: ImageSourcePropType;
  tile: string;
  ink: string;
  /** The mark with its lettering, wider than tall and in its own colours. */
  wordmark?: boolean;
}

/**
 * A window that comes up from the foot of the screen (GlimStone's sheet): a
 * grip, for a question the picture of what it does, the title, what it holds,
 * and its buttons in a foot at the end. A tap on the scrim, the back gesture or
 * pulling the head down closes it. Under a logo the title is only spoken, since
 * the logo says it already.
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
  tall = false,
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
  /** As tall as the screen allows, for a page that scrolls by itself. */
  tall?: boolean;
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
  // Android reports the keyboard without the navigation bar below it.
  const below = keyboard + insets.bottom + 8;
  const room = height - insets.top - 16 - below;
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
              bottom: below,
              maxHeight: room,
              height: tall ? room : undefined,
              borderRadius: corners.card.borderRadius + 4,
              backgroundColor: c.overlay,
              boxShadow: floatShadow(dark),
              transform: [{ translateY: drop }],
            },
          ]}
        >
          <FloatingPalette>
            <View {...pull.panHandlers}>
              <View style={staged ? [styles.stage, { backgroundColor: logo?.tile ?? c.surface2 }] : styles.pull}>
                <View style={[styles.grip, { backgroundColor: logo?.ink ?? c.toggleOff }]} />
                {logo ? (
                  <View style={styles.logo} accessible accessibilityRole="header" accessibilityLabel={title}>
                    <Image
                      source={logo.source}
                      style={logo.wordmark ? styles.wordmark : styles.logoMark}
                      tintColor={logo.wordmark ? undefined : logo.ink}
                      resizeMode="contain"
                    />
                  </View>
                ) : art ? (
                  <WindowPicture kind={art} />
                ) : null}
              </View>
              {logo ? null : (
                <View style={[styles.shead, art ? styles.under : null]}>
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
              )}
            </View>
            {tall ? (
              <View style={styles.page}>{children}</View>
            ) : children ? (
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
  logo: { height: 88, justifyContent: 'center' },
  logoMark: { width: 64, height: 64 },
  wordmark: { width: 240, height: 52 },
  grip: { width: 36, height: 4, borderRadius: 2, alignSelf: 'center', marginBottom: 12, opacity: 0.6 },
  shead: { gap: 6, paddingBottom: 12, paddingHorizontal: 20 },
  under: { paddingTop: 20 },
  titleLine: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  title: { flexShrink: 1, fontSize: 18, lineHeight: 23, fontWeight: '600', letterSpacing: -0.18 },
  sub: { fontSize: TYPE.body, lineHeight: 21 },
  sbody: { flexGrow: 0 },
  sbodyIn: { paddingTop: 4, paddingBottom: 16, paddingHorizontal: 20 },
  page: { flex: 1, paddingTop: 12, paddingHorizontal: 12 },
  sfoot: { paddingTop: 12, paddingBottom: 20, paddingHorizontal: 20 },
});
