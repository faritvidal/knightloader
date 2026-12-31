import { useEffect, useState } from 'react';
import { Keyboard } from 'react-native';

/**
 * The height the keyboard covers, 0 without one. Android covers a modal's
 * window with the keyboard instead of resizing it, and reports the keyboard
 * without the navigation bar below it.
 */
export function useKeyboardHeight(): number {
  const [keyboard, setKeyboard] = useState(0);
  useEffect(() => {
    const shown = Keyboard.addListener('keyboardDidShow', (e) => setKeyboard(e.endCoordinates.height));
    const hidden = Keyboard.addListener('keyboardDidHide', () => setKeyboard(0));
    return () => {
      shown.remove();
      hidden.remove();
    };
  }, []);
  return keyboard;
}
