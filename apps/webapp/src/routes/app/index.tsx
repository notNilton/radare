import { createRoute } from '@tanstack/react-router';
import { appLayoutRoute } from './_layout';
import { lazyRouteComponent } from '../../components/Route/LazyRoute';

const OperationsHubRoute = lazyRouteComponent(
  () => import('./dashboard/OperationsHub').then((module) => ({
    default: module.OperationsHub,
  })),
  'operação',
);

export const homeRoute = createRoute({
  getParentRoute: () => appLayoutRoute,
  path: '/',
  component: OperationsHubRoute,
});
