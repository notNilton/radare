import { createRoute } from '@tanstack/react-router';
import { appLayoutRoute } from './_layout';
import { OperationsHub } from './dashboard/OperationsHub';

export const homeRoute = createRoute({
  getParentRoute: () => appLayoutRoute,
  path: '/',
  component: OperationsHub,
});
