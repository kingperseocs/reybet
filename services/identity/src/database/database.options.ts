import { DataSourceOptions } from "typeorm";
import { CreateUsers1798239600000 } from "./migrations/1798239600000-CreateUsers";


export function databaseOptions(url: string): DataSourceOptions {
  return {
    type: 'postgres',
    url,
    entities: [],
    migrations: [CreateUsers1798239600000],
    synchronize: false, 
  };
}