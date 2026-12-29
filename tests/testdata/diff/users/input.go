package users

type Input struct {
	ID string `query:"id" binding:"required"`
}
