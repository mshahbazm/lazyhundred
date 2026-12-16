import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'

/** clsx + tailwind-merge, so a caller's class wins over a component's own. */
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}
