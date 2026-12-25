import { WeakPasswordError } from './users.errors';

export const MIN_PASSWORD_BYTES = 8;
export const MAX_PASSWORD_BYTES = 72;

export function validatePassword(plain: string): void {
    const size = Buffer.byteLength(plain, 'utf8')
    if (size < MIN_PASSWORD_BYTES || size > MAX_PASSWORD_BYTES) {
        throw new WeakPasswordError();
    }
}