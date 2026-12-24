import { createRoute } from '@tanstack/react-router';
import { appLayoutRoute } from './_layout';
import { lazyRouteComponent } from '../../components/Route/LazyRoute';

const WorkspacePageRoute = lazyRouteComponent(
  () => import('./index/WorkspacePage').then((module) => ({
    default: module.WorkspacePage,
  })),
  'planta P&ID',
  'canvas',
);

export const plantRoute = createRoute({
  getParentRoute: () => appLayoutRoute,
  path: '/plant',
  component: WorkspacePageRoute,
});
