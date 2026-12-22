import type { ComponentProps } from 'react';
import { Link } from 'react-router';

export type ButtonVariante = 'sekundaer' | 'primaer' | 'gefaehrlich';

const klasse = (v: ButtonVariante, extra?: string) =>
  ['btn', v === 'primaer' && 'btn-primaer', v === 'gefaehrlich' && 'btn-gefaehrlich', extra].filter(Boolean).join(' ');

type ButtonProps = ComponentProps<'button'> & { variante?: ButtonVariante };

/** Beschriftung als Verb: «Eintragen», «Nochmals versuchen». */
export function Button({ variante = 'sekundaer', className, type = 'button', ...rest }: ButtonProps) {
  return <button type={type} className={klasse(variante, className)} {...rest} />;
}

/** Link, der wie ein Button aussieht (Navigation, kein Aktion). */
export function ButtonLink({
  variante = 'sekundaer',
  className,
  ...rest
}: ComponentProps<typeof Link> & { variante?: ButtonVariante }) {
  return <Link className={klasse(variante, className)} {...rest} />;
}
