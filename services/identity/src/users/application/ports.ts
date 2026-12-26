import { User } from "../domain/user";


export abstract class UserRepository {
    abstract create(user: User): Promise<void>
}

export abstract class PasswordHasher {
    abstract hash(plain:string): Promise<string>
}