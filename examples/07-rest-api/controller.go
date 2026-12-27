package main

import (
	"context"

	"github.com/1111mp/nestix/route"
)

// @Controller /
type Controller struct {
	Store *Store `inject:""`
}

type createInput struct {
	Title string `json:"title" binding:"required,max=120"`
}

type taskID struct {
	ID int `uri:"id" binding:"min=1"`
}

type updateInput struct {
	DryRun *bool  `query:"dryRun" json:"-"`
	ID     int    `uri:"id" json:"-" binding:"min=1"`
	Title  string `json:"title" binding:"required,max=120"`
}

func missing() error { return &route.Error{Status: 404, Code: "TASK_NOT_FOUND"} }

// @POST /tasks
func (c *Controller) Create(_ context.Context, in createInput) (Task, error) {
	return c.Store.Create(in.Title), nil
}

// @GET /tasks
func (c *Controller) List(context.Context, struct{}) ([]Task, error) {
	return c.Store.List(), nil
}

// @GET /tasks/:id
func (c *Controller) Get(_ context.Context, in taskID) (Task, error) {
	task, ok := c.Store.Get(in.ID)
	if !ok {
		return Task{}, missing()
	}
	return task, nil
}

// @PUT /tasks/:id
func (c *Controller) Update(_ context.Context, in updateInput) (Task, error) {
	if in.DryRun != nil && *in.DryRun {
		task, ok := c.Store.Get(in.ID)
		if !ok {
			return Task{}, missing()
		}
		task.Title = in.Title
		return task, nil
	}
	task, ok := c.Store.Update(in.ID, in.Title)
	if !ok {
		return Task{}, missing()
	}
	return task, nil
}

// @DELETE /tasks/:id
func (c *Controller) Delete(_ context.Context, in taskID) (Task, error) {
	task, ok := c.Store.Delete(in.ID)
	if !ok {
		return Task{}, missing()
	}
	return task, nil
}
