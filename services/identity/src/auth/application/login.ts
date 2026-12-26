import { AccountInactiveError, InvalidCredentialsError } from "../domain/auth.errors";
import { AccessToken, PasswordComparer, TokenIssuer, UserFinder } from "./ports";


export class Login {

    constructor(
        private readonly users: UserFinder,
        private readonly passwords: PasswordComparer,
        private readonly tokens: TokenIssuer,
        private readonly dummyHash: string,
    ){}


    async execute(email: string, password: string): Promise<AccessToken>{
        const user = await this.users.findByEmail(email.trim().toLocaleLowerCase())

        const matches = await this.passwords.compare(password, user?.passwordHash ?? this.dummyHash)
    
        if (!user || !matches) {
            throw new InvalidCredentialsError()
        }

        if (!user.isActive()){
            throw new AccountInactiveError()
        }

        return this.tokens.issue(user.id)
    }

}