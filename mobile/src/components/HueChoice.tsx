import { useState, type ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { useT, type TranslationKey } from '../i18n/I18nContext';
import { SYSTEM_ACCENT } from '../theme/accentSource';
import { useAppearance } from '../theme/AppearanceContext';
import {
  RAINBOW,
  accentChecked,
  accentChoices,
  accentOwn,
  contrastOn,
  presetName,
  toneChecked,
  toneChoices,
  toneOwn,
} from '../theme/appearance';
import ColorPicker from './ColorPicker';
import { AccentSystem } from './IconBadge';

// The accent row and the ground tone row of the Look card, GlimStone's
// AccentChoice and ToneChoice: the eight presets as fixed examples between the
// colour the row starts from and a disc of one's own that opens the picker.

/** An own colour not mixed yet shows the whole palette, as the web's conic disc does. */
const OWN_UNMIXED = `linear-gradient(135deg, ${RAINBOW.join(', ')})`;

function Disc({
  label,
  hint,
  checked,
  role,
  fill,
  onPress,
  children,
}: {
  label: string;
  hint?: string;
  checked: boolean;
  role: 'radio' | 'button';
  fill: object;
  onPress: () => void;
  children?: ReactNode;
}) {
  const { c, corners } = useAppearance();
  return (
    <Pressable
      accessibilityRole={role}
      accessibilityLabel={label}
      accessibilityHint={hint}
      accessibilityState={role === 'radio' ? { checked } : { selected: checked }}
      onPress={onPress}
      style={[styles.disc, corners.pill, { borderColor: checked ? c.text : c.border }]}
    >
      <View style={[styles.discFill, corners.pill, fill]}>{children}</View>
    </Pressable>
  );
}

function OwnDisc({ mixed, onPress }: { mixed: string | undefined; onPress: () => void }) {
  const { t } = useT();
  return (
    <Disc
      role="button"
      label={mixed ? `${t('settings.hueOwn')} ${mixed}` : t('settings.hueOwn')}
      hint={mixed ? undefined : t('settings.hueOwnHint')}
      checked={!!mixed}
      fill={mixed ? { backgroundColor: mixed } : { backgroundImage: OWN_UNMIXED }}
      onPress={onPress}
    />
  );
}

const presetLabel = (hex: string) => `settings.hue.${presetName(hex)}` as TranslationKey;

/** The accent row: the system's colour behind the wand where the phone has one, the presets, and an own colour. */
export function AccentChoice({ label }: { label: string }) {
  const { t } = useT();
  const { accent, accentSetting, setAccent, systemAccent } = useAppearance();
  const [mixing, setMixing] = useState(false);
  const checked = accentChecked(accentSetting, systemAccent);
  const mixed = accentOwn(accentSetting);
  return (
    <View accessibilityRole="radiogroup" accessibilityLabel={label} style={styles.row}>
      {accentChoices(systemAccent).map((choice, at) =>
        choice === SYSTEM_ACCENT ? (
          <Disc
            key={choice}
            role="radio"
            label={t('settings.accentSystem')}
            hint={t('settings.accentSystemHint')}
            checked={at === checked}
            fill={[styles.centre, { backgroundColor: systemAccent }]}
            onPress={() => setAccent(SYSTEM_ACCENT)}
          >
            <AccentSystem color={contrastOn(systemAccent!)} size={12} />
          </Disc>
        ) : (
          <Disc
            key={choice}
            role="radio"
            label={t(presetLabel(choice))}
            checked={at === checked}
            fill={{ backgroundColor: choice }}
            onPress={() => setAccent(choice)}
          />
        ),
      )}
      <OwnDisc mixed={mixed} onPress={() => setMixing(true)} />
      <ColorPicker visible={mixing} initial={accent} onPick={setAccent} onClose={() => setMixing(false)} />
    </View>
  );
}

/** The ground tone row: the accent it follows as a ring, the presets, and an own colour. */
export function ToneChoice({ label }: { label: string }) {
  const { t } = useT();
  const { accent, tone, setTone } = useAppearance();
  const [mixing, setMixing] = useState(false);
  const checked = toneChecked(tone);
  const mixed = toneOwn(tone);
  return (
    <View accessibilityRole="radiogroup" accessibilityLabel={label} style={styles.row}>
      {toneChoices().map((choice, at) => (
        <Disc
          key={choice || 'accent'}
          role="radio"
          label={choice ? t(presetLabel(choice)) : t('settings.toneFollow')}
          checked={at === checked}
          fill={choice ? { backgroundColor: choice } : [styles.follow, { borderColor: accent }]}
          onPress={() => setTone(choice || undefined)}
        />
      ))}
      <OwnDisc mixed={mixed} onPress={() => setMixing(true)} />
      <ColorPicker visible={mixing} initial={tone ?? accent} onPick={setTone} onClose={() => setMixing(false)} />
    </View>
  );
}

const styles = StyleSheet.create({
  // One line at any phone width: the discs share what the row has, up to the
  // web's 2rem each.
  row: { flexDirection: 'row', alignItems: 'center', gap: 2 },
  disc: { flex: 1, maxWidth: 32, aspectRatio: 1, borderWidth: 2, padding: 2 },
  discFill: { flex: 1 },
  centre: { alignItems: 'center', justifyContent: 'center' },
  // The accent the stone follows, drawn as a ring so it stands apart from the
  // preset of the same colour beside it.
  follow: { borderWidth: 5 },
});
