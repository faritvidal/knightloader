import { useId } from 'react';
import { NumberInput } from '../../../components/ui';

/**
 * UnitField is a whole number with its unit inside the box, as the speed field
 * shows it. Without a unit it keeps the same width, so a card's fields line up.
 */
export function UnitField({
  value,
  onChange,
  min,
  max,
  label,
  unit,
}: {
  value: number;
  onChange: (next: number) => void;
  min?: number;
  max?: number;
  label: string;
  unit?: string;
}) {
  const unitId = useId();
  return (
    <span className="glim-rate relative block w-32">
      <NumberInput
        value={value}
        min={min}
        max={max}
        aria-label={label}
        aria-describedby={unit ? unitId : undefined}
        onValue={onChange}
        className={unit ? 'glim-rate-input pe-16' : 'glim-rate-input'}
      />
      {unit && (
        <span
          id={unitId}
          className="glim-rate-unit pointer-events-none absolute end-7 top-1/2 -translate-y-1/2 text-sm text-stone-textSub"
        >
          {unit}
        </span>
      )}
    </span>
  );
}
