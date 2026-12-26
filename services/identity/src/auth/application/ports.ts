import { User } from "../../users/domain/user";


export abstract class UserFinder {
    abstract findByEmail(email: string): Promise<User | null>;
}

export abstract class PasswordComparer {
    abstract compare(plain: string, hash:string): Promise<boolean>;
}

export interface AccessToken {
    token: string;
    expiresInSeconds: number;
}

export abstract class TokenIssuer {
    abstract issue(userId: string): Promise<AccessToken>;
}