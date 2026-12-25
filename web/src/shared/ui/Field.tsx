import { type ComponentPropsWithRef, type ReactNode, type TextareaHTMLAttributes } from 'react';
import { Input as BaseInput } from '@base-ui/react/input';

export interface InputProps extends Omit<ComponentPropsWithRef<typeof BaseInput>, 'className' | 'size'> {
  inputSize?: 'md' | 'sm';
  className?: string;
}

/**
 * Unified single-line input primitive powered by @base-ui/react/input.
 */
export function Input({ inputSize = 'md', className, ...rest }: InputProps) {
  return (
    <BaseInput
      className={['budde-input', inputSize === 'sm' ? 'is-compact' : '', className].filter(Boolean).join(' ')}
      {...rest}
    />
  );
}

export interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  className?: string;
}

/**
 * Unified multi-line textarea styled consistently with Input.
 */
export function Textarea({ className, rows = 3, ...rest }: TextareaProps) {
  return (
    <textarea
      rows={rows}
      className={['budde-input budde-textarea', className].filter(Boolean).join(' ')}
      {...rest}
    />
  );
}

/**
 * Unified form field wrapper (label + control + optional hint/error).
 */
export function FormField({
  label,
  hint,
  error,
  htmlFor,
  className,
  children,
}: {
  label: ReactNode;
  hint?: ReactNode;
  error?: ReactNode;
  htmlFor?: string;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div className={['budde-field', className].filter(Boolean).join(' ')}>
      <label className="budde-field-label" htmlFor={htmlFor}>
        {label}
      </label>
      {children}
      {error ? (
        <span className="budde-field-error" role="alert">
          {error}
        </span>
      ) : hint ? (
        <span className="budde-field-hint">{hint}</span>
      ) : null}
    </div>
  );
}
