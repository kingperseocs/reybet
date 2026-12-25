import { DataSourceOptions } from "typeorm";
import { CreateUsers1798239600000 } from "./migrations/1798239600000-CreateUsers";
import { UserEntity } from "../users/infrastructure/user.entity";


export function databaseOptions(url: string): DataSourceOptions {
  return {
    type: 'postgres',
    url,
    entities: [UserEntity],
    migrations: [CreateUsers1798239600000],
    synchronize: false, 
  };
}