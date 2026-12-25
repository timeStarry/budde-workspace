import { Slider as BaseSlider } from '@base-ui/react/slider';

/**
 * Accessible range slider powered by @base-ui/react/slider.
 */
export function Slider({
  id,
  value,
  min,
  max,
  step = 1,
  onValueChange,
  ariaLabel,
  disabled = false,
}: {
  id?: string;
  value: number;
  min: number;
  max: number;
  step?: number;
  onValueChange: (value: number) => void;
  ariaLabel: string;
  disabled?: boolean;
}) {
  return (
    <BaseSlider.Root
      id={id}
      value={value}
      min={min}
      max={max}
      step={step}
      disabled={disabled}
      onValueChange={(next) => {
        const v = Array.isArray(next) ? next[0] : next;
        if (typeof v === 'number' && Number.isFinite(v)) {
          onValueChange(v);
        }
      }}
      className="budde-slider-root"
    >
      <BaseSlider.Control className="budde-slider-control">
        <BaseSlider.Track className="budde-slider-track">
          <BaseSlider.Indicator className="budde-slider-indicator" />
          <BaseSlider.Thumb className="budde-slider-thumb" aria-label={ariaLabel} />
        </BaseSlider.Track>
      </BaseSlider.Control>
    </BaseSlider.Root>
  );
}
