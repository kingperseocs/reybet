import 'reflect-metadata';
import { DataSource } from 'typeorm';
import { databaseOptions } from './database.options';

const url = process.env.DATABASE_URL;
if (!url) {
  throw new Error('DATABASE_URL es obligatoria');
}

export default new DataSource(databaseOptions(url));