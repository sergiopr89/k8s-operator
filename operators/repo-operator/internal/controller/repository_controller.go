/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/tools/record"

	repositoryv1alpha1 "github.com/sergiopr89/repo-operator/api/v1alpha1"
	"github.com/sergiopr89/repo-operator/internal/reposerver"
)

const repositoryFinalizer = "repository.example.com/finalizer"
const creatingDelay = 10 * time.Second
const pollingInterval = 30 * time.Second

// RepositoryReconciler reconciles a Repository object
type RepositoryReconciler struct {
	client.Client
	Scheme *runtime.Scheme

	RepositoryClient reposerver.RepositoryClient
	Recorder         record.EventRecorder
}

// Event helper
func (r *RepositoryReconciler) emitEvent(
	repo *repositoryv1alpha1.Repository,
	eventType string,
	reason string,
	message string,
) {
	if r.Recorder == nil {
		return
	}

	r.Recorder.Event(repo, eventType, reason, message)
}

// +kubebuilder:rbac:groups=repository.example.com,resources=repositories,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=repository.example.com,resources=repositories/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=repository.example.com,resources=repositories/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the Repository object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.25.0/pkg/reconcile
func (r *RepositoryReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	repo := &repositoryv1alpha1.Repository{}

	err := r.Get(ctx, req.NamespacedName, repo)
	if err != nil {
		if apierrors.IsNotFound(err) {
			log.Info("Repository resource not found")
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	log.Info(
		"Reconciling Repository",
		"name", repo.Name,
		"namespace", repo.Namespace,
		"url", repo.Spec.URL,
		"state", repo.Status.State,
	)

	// DELETE
	if !repo.DeletionTimestamp.IsZero() {
		if controllerutil.ContainsFinalizer(repo, repositoryFinalizer) {
			log.Info("Handling Repository deletion", "url", repo.Spec.URL)

			remoteRepo, err := r.RepositoryClient.GetByURL(ctx, repo.Spec.URL)
			if err != nil {
				log.Error(err, "Failed to check remote repository before deletion")
				r.emitEvent(
					repo,
					corev1.EventTypeWarning,
					"DeletionFailed",
					"Failed to check remote repository before deletion",
				)
				return ctrl.Result{}, err
			}

			if remoteRepo != nil {
				log.Info("Deleting remote repository", "id", remoteRepo.ID)

				if err := r.RepositoryClient.Delete(ctx, remoteRepo.ID); err != nil {
					log.Error(err, "Failed to delete remote repository",
						"id", remoteRepo.ID,
					)
					r.emitEvent(
						repo,
						corev1.EventTypeWarning,
						"DeletionFailed",
						"Failed to delete remote repository",
					)
					return ctrl.Result{}, err
				} else {
					log.Info("Remote repository already absent, skipping deletion")
				}
			}

			controllerutil.RemoveFinalizer(repo, repositoryFinalizer)

			if err := r.Update(ctx, repo); err != nil {
				return ctrl.Result{}, err
			}

			log.Info("Repository finalizer removed")
			r.emitEvent(
				repo,
				corev1.EventTypeNormal,
				"Deleted",
				"Remote repository cleanup completed successfully",
			)
		}

		return ctrl.Result{}, nil
	}

	// Ensure finalizer exists before creating remote resource.
	if !controllerutil.ContainsFinalizer(repo, repositoryFinalizer) {
		log.Info("Adding finalizer to Repository")

		controllerutil.AddFinalizer(repo, repositoryFinalizer)

		if err := r.Update(ctx, repo); err != nil {
			return ctrl.Result{}, err
		}

		return ctrl.Result{}, nil
	}

	// Initial state: Pending.
	if repo.Status.State == "" {
		repo.Status.State = "Pending"

		if err := r.Status().Update(ctx, repo); err != nil {
			return ctrl.Result{}, err
		}

		log.Info("Repository is Pending")
		r.emitEvent(
			repo,
			corev1.EventTypeNormal,
			"Pending",
			"Repository accepted and waiting for creation",
		)

		return ctrl.Result{
			RequeueAfter: 2 * time.Second,
		}, nil
	}

	// Simulate creation delay.
	if repo.Status.State == "Pending" {
		repo.Status.State = "Creating"

		if err := r.Status().Update(ctx, repo); err != nil {
			return ctrl.Result{}, err
		}

		log.Info("Repository is Creating")
		r.emitEvent(
			repo,
			corev1.EventTypeNormal,
			"Creating",
			"Starting remote repository creation",
		)

		return ctrl.Result{
			RequeueAfter: creatingDelay,
		}, nil
	}

	if repo.Status.State == "Creating" {
		// Proxy reference point for "when we entered Creating": the CR
		// creation time. The state machine runs within seconds of creation,
		// so this is accurate enough for the simulated delay. A durable
		// variant should persist status.creatingSince instead.
		elapsed := time.Since(repo.CreationTimestamp.Time)

		if elapsed < creatingDelay {
			remaining := creatingDelay - elapsed
			log.Info("Repository still Creating, waiting",
				"elapsed", elapsed.String(),
				"remaining", remaining.String(),
			)

			return ctrl.Result{
				RequeueAfter: remaining,
			}, nil
		}

		log.Info("Repository Creating delay elapsed, proceeding to create")
	}

	// CREATE: GET + POST if absent.
	remote, err := r.RepositoryClient.GetByURL(ctx, repo.Spec.URL)
	if err != nil {
		log.Error(err, "Failed to check remote repository")

		r.emitEvent(
			repo,
			corev1.EventTypeWarning,
			"RepositoryLookupFailed",
			"Failed to check whether the remote repository exists",
		)

		return ctrl.Result{}, err
	}

	if remote == nil {
		log.Info("Remote repository not found, creating it",
			"name", repo.Name,
			"url", repo.Spec.URL,
		)

		remote, err = r.RepositoryClient.Create(
			ctx,
			repo.Name,
			repo.Spec.URL,
			repo.Spec.DefaultBranch,
		)
		if err != nil {
			log.Error(err, "Failed to create remote repository")

			r.emitEvent(
				repo,
				corev1.EventTypeWarning,
				"CreationFailed",
				"Failed to create remote repository",
			)

			return ctrl.Result{}, err
		}
	} else {
		log.Info("Remote repository already exists",
			"id", remote.ID,
			"url", remote.URL,
		)
	}

	// Update Status.
	newCreatedAt := metav1.NewTime(remote.CreatedAt)

	if repo.Status.ID != remote.ID ||
		!repo.Status.CreatedAt.Equal(&newCreatedAt) ||
		repo.Status.State != "Created" {

		repo.Status.ID = remote.ID
		repo.Status.CreatedAt = newCreatedAt
		repo.Status.State = "Created"

		if err := r.Status().Update(ctx, repo); err != nil {
			return ctrl.Result{}, err
		}

		log.Info("Repository is Created", "id", remote.ID)
		r.emitEvent(
			repo,
			corev1.EventTypeNormal,
			"Created",
			"Remote repository created or already exists",
		)
	}

	return ctrl.Result{
		RequeueAfter: pollingInterval,
	}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *RepositoryReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&repositoryv1alpha1.Repository{}).
		Named("repository").
		Complete(r)
}
