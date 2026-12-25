import { type ComponentPropsWithRef } from 'react';
import { Button as BaseButton } from '@base-ui/react/button';

export type ButtonVariant = 'secondary' | 'primary' | 'danger' | 'ghost' | 'selected';
export type ButtonSize = 'md' | 'sm' | 'block';

export interface ButtonProps extends Omit<ComponentPropsWithRef<typeof BaseButton>, 'className'> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  className?: string;
}

/**
 * Unified button primitive powered by @base-ui/react/button.
 * Strictly consumes Precision Daylight control tokens via workbench.css.
 */
export function Button({
  variant = 'secondary',
  size = 'md',
  type = 'button',
  className,
  ...rest
}: ButtonProps) {
  const variantClass =
    variant === 'primary'
      ? 'is-primary'
      : variant === 'danger'
      ? 'is-danger'
      : variant === 'ghost'
      ? 'is-ghost'
      : variant === 'selected'
      ? 'is-selected'
      : '';
  const sizeClass = size === 'sm' ? 'is-compact' : size === 'block' ? 'is-block' : '';

  return (
    <BaseButton
      type={type}
      className={['budde-btn', variantClass, sizeClass, className].filter(Boolean).join(' ')}
      {...rest}
    />
  );
}
